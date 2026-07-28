package store_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/mateusfdl/mmemo/internal/rec"
	"github.com/mateusfdl/mmemo/internal/store"
)

const (
	firstRecord  = "#00000000 2026-07-28 0 74a67ab17e087f41 hello"
	secondRecord = "#00000001 2026-07-28 1 9cad4608656d8016 salient one"
)

func padded(prefix string) string {
	return prefix + strings.Repeat(" ", rec.Len-1-len(prefix)) + "\n"
}

func created(t *testing.T) (*store.Store, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "memory")
	s, err := store.Create(dir)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return s, dir
}

func fill(t *testing.T, dir string, count int) {
	t.Helper()
	buf := make([]byte, 0, count*rec.Len)
	prev := rec.Genesis
	for i := range count {
		encoded, err := rec.Encode(rec.Record{ID: i, Date: "2026-07-28", Text: fmt.Sprintf("memory %d", i)}, prev)
		if err != nil {
			t.Fatalf("Encode %d: %v", i, err)
		}
		decoded, err := rec.Decode(encoded)
		if err != nil {
			t.Fatalf("Decode %d: %v", i, err)
		}
		prev = decoded.Hash
		buf = append(buf, encoded...)
	}
	if err := os.WriteFile(filepath.Join(dir, "LOG"), buf, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}

func TestOpenRequiresAnInitializedStore(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "memory")

	if _, err := store.Open(dir); !errors.Is(err, store.ErrNotInitialized) {
		t.Fatalf("err = %v, want ErrNotInitialized", err)
	}

	if _, err := store.Create(dir); err != nil {
		t.Fatalf("Create: %v", err)
	}
	s, err := store.Open(dir)
	if err != nil {
		t.Fatalf("Open after Create: %v", err)
	}
	count, err := s.Count()
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if count != 0 {
		t.Fatalf("Count = %d, want 0", count)
	}
}

func TestCreateIsIdempotent(t *testing.T) {
	s, dir := created(t)
	if _, err := s.Append("2026-07-28", false, "hello"); err != nil {
		t.Fatalf("Append: %v", err)
	}

	again, err := store.Create(dir)
	if err != nil {
		t.Fatalf("Create again: %v", err)
	}
	count, err := again.Count()
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if count != 1 {
		t.Fatalf("Count = %d, want 1", count)
	}
}

func TestAppendWritesByteExactRecords(t *testing.T) {
	s, dir := created(t)

	first, err := s.Append("2026-07-28", false, "hello")
	if err != nil {
		t.Fatalf("Append first: %v", err)
	}
	second, err := s.Append("2026-07-28", true, "salient one")
	if err != nil {
		t.Fatalf("Append second: %v", err)
	}

	if first.ID != 0 || second.ID != 1 {
		t.Fatalf("ids = %d, %d, want 0, 1", first.ID, second.ID)
	}
	if first.Hash != "74a67ab17e087f41" || second.Hash != "9cad4608656d8016" {
		t.Fatalf("hashes = %q, %q", first.Hash, second.Hash)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "LOG"))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	want := padded(firstRecord) + padded(secondRecord)
	if string(raw) != want {
		t.Fatalf("log mismatch\ngot  %q\nwant %q", string(raw), want)
	}
}

func TestAppendTrimsAndReportsStoredText(t *testing.T) {
	s, _ := created(t)

	got, err := s.Append("2026-07-28", false, "  spaced out  ")
	if err != nil {
		t.Fatalf("Append: %v", err)
	}
	want := rec.Record{ID: 0, Date: "2026-07-28", Salient: false, Hash: got.Hash, Text: "spaced out"}
	if got != want {
		t.Fatalf("record = %+v, want %+v", got, want)
	}
}

func TestAppendRejectsInvalidText(t *testing.T) {
	s, _ := created(t)

	if _, err := s.Append("2026-07-28", false, ""); !errors.Is(err, rec.ErrTextEmpty) {
		t.Fatalf("err = %v, want ErrTextEmpty", err)
	}
	if _, err := s.Append("2026-07-28", false, strings.Repeat("x", 281)); !errors.Is(err, rec.ErrTextTooLong) {
		t.Fatalf("err = %v, want ErrTextTooLong", err)
	}
	count, err := s.Count()
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if count != 0 {
		t.Fatalf("Count = %d, want 0", count)
	}
}

func TestAppendKeepsDatesNonDecreasing(t *testing.T) {
	s, _ := created(t)

	if _, err := s.Append("2026-07-28", false, "first"); err != nil {
		t.Fatalf("Append first: %v", err)
	}
	skewed, err := s.Append("2026-07-20", false, "clock went backwards")
	if err != nil {
		t.Fatalf("Append skewed: %v", err)
	}
	if skewed.Date != "2026-07-28" {
		t.Fatalf("date = %q, want %q", skewed.Date, "2026-07-28")
	}

	forward, err := s.Append("2026-08-01", false, "later")
	if err != nil {
		t.Fatalf("Append forward: %v", err)
	}
	if forward.Date != "2026-08-01" {
		t.Fatalf("date = %q, want %q", forward.Date, "2026-08-01")
	}
}

func TestGetReturnsRecordByPosition(t *testing.T) {
	s, _ := created(t)
	for i := range 5 {
		if _, err := s.Append("2026-07-28", false, fmt.Sprintf("memory %d", i)); err != nil {
			t.Fatalf("Append %d: %v", i, err)
		}
	}

	got, err := s.Get(3)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.ID != 3 || got.Text != "memory 3" {
		t.Fatalf("record = %+v", got)
	}
}

func TestGetOutOfRange(t *testing.T) {
	s, _ := created(t)
	if _, err := s.Append("2026-07-28", false, "only one"); err != nil {
		t.Fatalf("Append: %v", err)
	}

	tests := []struct {
		name string
		id   int
		want error
	}{
		{"past the end", 1, store.ErrMemoryNotFound},
		{"far past the end", 900, store.ErrMemoryNotFound},
		{"negative", -1, store.ErrBadRange},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := s.Get(tt.id); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestSliceReturnsContiguousRange(t *testing.T) {
	s, _ := created(t)
	for i := range 6 {
		if _, err := s.Append("2026-07-28", false, fmt.Sprintf("memory %d", i)); err != nil {
			t.Fatalf("Append %d: %v", i, err)
		}
	}

	got, err := s.Slice(2, 5)
	if err != nil {
		t.Fatalf("Slice: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("len = %d, want 3", len(got))
	}
	for i, r := range got {
		if r.ID != i+2 || r.Text != fmt.Sprintf("memory %d", i+2) {
			t.Fatalf("record %d = %+v", i, r)
		}
	}

	empty, err := s.Slice(2, 2)
	if err != nil {
		t.Fatalf("empty Slice: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("empty Slice len = %d, want 0", len(empty))
	}

	if _, err := s.Slice(4, 2); !errors.Is(err, store.ErrBadRange) {
		t.Fatalf("reversed range err = %v, want ErrBadRange", err)
	}
	if _, err := s.Slice(4, 9); !errors.Is(err, store.ErrMemoryNotFound) {
		t.Fatalf("overrun err = %v, want ErrMemoryNotFound", err)
	}
}

func TestScanStreamsEveryRecordInOrder(t *testing.T) {
	s, dir := created(t)
	fill(t, dir, 9000)

	seen := 0
	err := s.Scan(func(r rec.Record) error {
		if r.ID != seen {
			return fmt.Errorf("out of order: got #%d, want #%d", r.ID, seen)
		}
		seen++
		return nil
	})
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if seen != 9000 {
		t.Fatalf("scanned %d, want 9000", seen)
	}
}

func TestScanStopsOnCallbackError(t *testing.T) {
	s, _ := created(t)
	for i := range 10 {
		if _, err := s.Append("2026-07-28", false, fmt.Sprintf("memory %d", i)); err != nil {
			t.Fatalf("Append %d: %v", i, err)
		}
	}

	stop := errors.New("stop")
	seen := 0
	err := s.Scan(func(rec.Record) error {
		seen++
		if seen == 4 {
			return stop
		}
		return nil
	})
	if !errors.Is(err, stop) {
		t.Fatalf("err = %v, want stop", err)
	}
	if seen != 4 {
		t.Fatalf("scanned %d, want 4", seen)
	}
}

func TestTornTailIsRepairedBeforeNextAppend(t *testing.T) {
	tests := []struct {
		name      string
		trailing  int
		wantNext  int
		wantCount int
	}{
		{"one stray byte", 1, 2, 3},
		{"half a record", rec.Len / 2, 2, 3},
		{"all but one byte", rec.Len - 1, 2, 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, dir := created(t)
			for i := range 2 {
				if _, err := s.Append("2026-07-28", false, fmt.Sprintf("memory %d", i)); err != nil {
					t.Fatalf("Append %d: %v", i, err)
				}
			}

			logPath := filepath.Join(dir, "LOG")
			file, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o644)
			if err != nil {
				t.Fatalf("OpenFile: %v", err)
			}
			if _, err := file.Write([]byte(strings.Repeat("x", tt.trailing))); err != nil {
				t.Fatalf("Write torn tail: %v", err)
			}
			if err := file.Close(); err != nil {
				t.Fatalf("Close: %v", err)
			}

			next, err := s.Append("2026-07-28", false, "after the crash")
			if err != nil {
				t.Fatalf("Append after crash: %v", err)
			}
			if next.ID != tt.wantNext {
				t.Fatalf("id = %d, want %d", next.ID, tt.wantNext)
			}

			count, err := s.Count()
			if err != nil {
				t.Fatalf("Count: %v", err)
			}
			if count != tt.wantCount {
				t.Fatalf("Count = %d, want %d", count, tt.wantCount)
			}

			info, err := os.Stat(logPath)
			if err != nil {
				t.Fatalf("Stat: %v", err)
			}
			if info.Size()%rec.Len != 0 {
				t.Fatalf("log size %d is not a multiple of %d", info.Size(), rec.Len)
			}
		})
	}
}

func TestRepairedTailKeepsTheChainValid(t *testing.T) {
	s, dir := created(t)
	if _, err := s.Append("2026-07-28", false, "first"); err != nil {
		t.Fatalf("Append: %v", err)
	}

	file, err := os.OpenFile(filepath.Join(dir, "LOG"), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	if _, err := file.Write([]byte("garbage")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if _, err := s.Append("2026-07-28", false, "second"); err != nil {
		t.Fatalf("Append after repair: %v", err)
	}

	first, err := s.Get(0)
	if err != nil {
		t.Fatalf("Get 0: %v", err)
	}
	second, err := s.Get(1)
	if err != nil {
		t.Fatalf("Get 1: %v", err)
	}
	if err := rec.Verify(first, rec.Genesis); err != nil {
		t.Fatalf("Verify 0: %v", err)
	}
	if err := rec.Verify(second, first.Hash); err != nil {
		t.Fatalf("Verify 1: %v", err)
	}
}

func TestWithLockSerializesGoroutines(t *testing.T) {
	s, _ := created(t)

	var mu sync.Mutex
	inside := 0
	peak := 0
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := s.WithLock(func() error {
				mu.Lock()
				inside++
				if inside > peak {
					peak = inside
				}
				mu.Unlock()
				mu.Lock()
				inside--
				mu.Unlock()
				return nil
			})
			if err != nil {
				t.Errorf("WithLock: %v", err)
			}
		}()
	}
	wg.Wait()

	if peak != 1 {
		t.Fatalf("peak concurrent holders = %d, want 1", peak)
	}
}

func TestConcurrentAppendsFromSeparateProcesses(t *testing.T) {
	if dir := os.Getenv("MMEMO_TEST_APPEND_DIR"); dir != "" {
		child, err := store.Open(dir)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(3)
		}
		if _, err := child.Append("2026-07-28", false, os.Getenv("MMEMO_TEST_APPEND_TEXT")); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(3)
		}
		os.Exit(0)
	}

	s, dir := created(t)
	const writers = 8

	var wg sync.WaitGroup
	for i := range writers {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			cmd := exec.Command(os.Args[0], "-test.run=TestConcurrentAppendsFromSeparateProcesses")
			cmd.Env = append(os.Environ(),
				"MMEMO_TEST_APPEND_DIR="+dir,
				fmt.Sprintf("MMEMO_TEST_APPEND_TEXT=writer %d", i))
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("writer %d: %v: %s", i, err, out)
			}
		}(i)
	}
	wg.Wait()

	count, err := s.Count()
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if count != writers {
		t.Fatalf("Count = %d, want %d", count, writers)
	}

	records, err := s.Slice(0, count)
	if err != nil {
		t.Fatalf("Slice: %v", err)
	}
	prev := rec.Genesis
	texts := map[string]bool{}
	for i, r := range records {
		if r.ID != i {
			t.Fatalf("record %d has id %d", i, r.ID)
		}
		if err := rec.Verify(r, prev); err != nil {
			t.Fatalf("Verify #%d: %v", i, err)
		}
		if texts[r.Text] {
			t.Fatalf("duplicate text %q", r.Text)
		}
		texts[r.Text] = true
		prev = r.Hash
	}
	if len(texts) != writers {
		t.Fatalf("distinct texts = %d, want %d", len(texts), writers)
	}
}

func TestVerifyChainAcceptsAHealthyLog(t *testing.T) {
	s, dir := created(t)
	fill(t, dir, 40)

	for _, from := range []int{0, 1, 17, 39, 40} {
		if err := s.VerifyChain(from); err != nil {
			t.Fatalf("VerifyChain(%d): %v", from, err)
		}
	}
}

func TestVerifyChainOnAnEmptyLog(t *testing.T) {
	s, _ := created(t)

	if err := s.VerifyChain(0); err != nil {
		t.Fatalf("VerifyChain: %v", err)
	}
}

func TestVerifyChainDetectsAMutatedRecord(t *testing.T) {
	s, dir := created(t)
	fill(t, dir, 5)

	logPath := filepath.Join(dir, "LOG")
	file, err := os.OpenFile(logPath, os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	if _, err := file.WriteAt([]byte("X"), rec.Offset(2)+40); err != nil {
		t.Fatalf("WriteAt: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if err := s.VerifyChain(0); !errors.Is(err, rec.ErrChainMismatch) {
		t.Fatalf("VerifyChain(0) = %v, want ErrChainMismatch", err)
	}
	if err := s.VerifyChain(3); err != nil {
		t.Fatalf("VerifyChain(3) anchored past the damage: %v", err)
	}
}

func TestVerifyChainReportsATornTail(t *testing.T) {
	s, dir := created(t)
	fill(t, dir, 3)

	file, err := os.OpenFile(filepath.Join(dir, "LOG"), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	if _, err := file.Write([]byte("half a record")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if err := s.VerifyChain(0); !errors.Is(err, store.ErrTornTail) {
		t.Fatalf("err = %v, want ErrTornTail", err)
	}
}

func TestVerifyChainRejectsAnImpossibleAnchor(t *testing.T) {
	s, dir := created(t)
	fill(t, dir, 3)

	if err := s.VerifyChain(-1); !errors.Is(err, store.ErrBadRange) {
		t.Fatalf("negative anchor err = %v, want ErrBadRange", err)
	}
	if err := s.VerifyChain(4); !errors.Is(err, store.ErrMemoryNotFound) {
		t.Fatalf("anchor past the end err = %v, want ErrMemoryNotFound", err)
	}
}

func TestScanFromSkipsThePrefix(t *testing.T) {
	s, dir := created(t)
	fill(t, dir, 10)

	var seen []int
	if err := s.ScanFrom(7, func(r rec.Record) error {
		seen = append(seen, r.ID)
		return nil
	}); err != nil {
		t.Fatalf("ScanFrom: %v", err)
	}
	if len(seen) != 3 || seen[0] != 7 || seen[1] != 8 || seen[2] != 9 {
		t.Fatalf("seen = %v, want [7 8 9]", seen)
	}
}

func fillDated(t *testing.T, dir string, dates []string) {
	t.Helper()
	buf := make([]byte, 0, len(dates)*rec.Len)
	prev := rec.Genesis
	for i, date := range dates {
		encoded, err := rec.Encode(rec.Record{ID: i, Date: date, Text: fmt.Sprintf("memory %d", i)}, prev)
		if err != nil {
			t.Fatalf("Encode %d: %v", i, err)
		}
		decoded, err := rec.Decode(encoded)
		if err != nil {
			t.Fatalf("Decode %d: %v", i, err)
		}
		prev = decoded.Hash
		buf = append(buf, encoded...)
	}
	if err := os.WriteFile(filepath.Join(dir, "LOG"), buf, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}

func TestDateRange(t *testing.T) {
	dates := []string{
		"2026-01-01", "2026-01-01", "2026-03-15", "2026-03-15",
		"2026-03-15", "2026-06-30", "2026-12-25",
	}

	tests := []struct {
		name   string
		since  string
		until  string
		wantLo int
		wantHi int
	}{
		{"everything", "", "", 0, 7},
		{"from the middle day", "2026-03-15", "", 2, 7},
		{"from a day with no memories", "2026-02-01", "", 2, 7},
		{"until the middle day", "", "2026-03-15", 0, 5},
		{"until a day with no memories", "", "2026-04-01", 0, 5},
		{"one day only", "2026-03-15", "2026-03-15", 2, 5},
		{"before everything", "", "2025-12-31", 0, 0},
		{"after everything", "2027-01-01", "", 7, 7},
		{"empty window", "2026-04-01", "2026-04-02", 5, 5},
		{"reversed window", "2026-06-30", "2026-01-01", 5, 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, dir := created(t)
			fillDated(t, dir, dates)

			lo, hi, err := s.DateRange(tt.since, tt.until)
			if err != nil {
				t.Fatalf("DateRange: %v", err)
			}
			if lo != tt.wantLo || hi != tt.wantHi {
				t.Fatalf("range = %d-%d, want %d-%d", lo, hi, tt.wantLo, tt.wantHi)
			}
		})
	}
}

func TestDateRangeOnAnEmptyLog(t *testing.T) {
	s, _ := created(t)

	lo, hi, err := s.DateRange("2026-01-01", "2026-12-31")
	if err != nil {
		t.Fatalf("DateRange: %v", err)
	}
	if lo != 0 || hi != 0 {
		t.Fatalf("range = %d-%d, want 0-0", lo, hi)
	}
}

func TestDateRangeRejectsBadDates(t *testing.T) {
	s, dir := created(t)
	fillDated(t, dir, []string{"2026-01-01"})

	if _, _, err := s.DateRange("yesterday", ""); !errors.Is(err, rec.ErrBadDate) {
		t.Fatalf("err = %v, want ErrBadDate", err)
	}
	if _, _, err := s.DateRange("", "2026-13-01"); !errors.Is(err, rec.ErrBadDate) {
		t.Fatalf("err = %v, want ErrBadDate", err)
	}
}
