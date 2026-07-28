package threads_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mateusfdl/mmemo/internal/rec"
	"github.com/mateusfdl/mmemo/internal/threads"
)

const today = "2026-07-28"

func opened(t *testing.T) (*threads.Store, string) {
	t.Helper()
	dir := t.TempDir()
	return threads.Open(dir), dir
}

func references(items []threads.Item) string {
	parts := make([]string, 0, len(items))
	for _, item := range items {
		parts = append(parts, item.Reference())
	}
	return strings.Join(parts, ",")
}

func TestLoadOfAnAbsentFile(t *testing.T) {
	store, _ := opened(t)

	state, err := store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(state.Threads) != 0 || len(state.Pins) != 0 {
		t.Fatalf("state = %+v, want empty", state)
	}
}

func TestTrackAndPinShareOneCounter(t *testing.T) {
	store, _ := opened(t)

	thread, err := store.Add(threads.Thread, today, "ship the benchmark suite")
	if err != nil {
		t.Fatalf("Add thread: %v", err)
	}
	pin, err := store.Add(threads.Pin, today, "the user is Matheus")
	if err != nil {
		t.Fatalf("Add pin: %v", err)
	}

	if thread.Reference() != "T0000" {
		t.Fatalf("thread reference = %q, want T0000", thread.Reference())
	}
	if pin.Reference() != "P0001" {
		t.Fatalf("pin reference = %q, want P0001", pin.Reference())
	}
}

func TestStateKeepsCreationOrder(t *testing.T) {
	store, _ := opened(t)
	for i := range 3 {
		if _, err := store.Add(threads.Thread, today, fmt.Sprintf("commitment %d", i)); err != nil {
			t.Fatalf("Add %d: %v", i, err)
		}
	}

	state, err := store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if references(state.Threads) != "T0000,T0001,T0002" {
		t.Fatalf("threads = %s", references(state.Threads))
	}
	if state.Threads[0].Line() != "T0000 2026-07-28 commitment 0" {
		t.Fatalf("line = %q", state.Threads[0].Line())
	}
}

func TestRemoveClosesOnlyTheNamedItem(t *testing.T) {
	store, _ := opened(t)
	for i := range 3 {
		if _, err := store.Add(threads.Thread, today, fmt.Sprintf("commitment %d", i)); err != nil {
			t.Fatalf("Add %d: %v", i, err)
		}
	}

	closed, err := store.Remove(threads.Thread, 1, today)
	if err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if closed.Text != "commitment 1" {
		t.Fatalf("closed = %+v", closed)
	}

	state, err := store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if references(state.Threads) != "T0000,T0002" {
		t.Fatalf("threads = %s, want T0000,T0002", references(state.Threads))
	}
}

func TestRemoveOfAnUnknownItem(t *testing.T) {
	store, _ := opened(t)
	if _, err := store.Add(threads.Thread, today, "the only one"); err != nil {
		t.Fatalf("Add: %v", err)
	}

	if _, err := store.Remove(threads.Thread, 9, today); !errors.Is(err, threads.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if _, err := store.Remove(threads.Pin, 0, today); !errors.Is(err, threads.ErrNotFound) {
		t.Fatalf("wrong kind err = %v, want ErrNotFound", err)
	}
}

func TestClosedIdsAreNeverReused(t *testing.T) {
	store, _ := opened(t)
	if _, err := store.Add(threads.Thread, today, "first"); err != nil {
		t.Fatalf("Add first: %v", err)
	}
	if _, err := store.Remove(threads.Thread, 0, today); err != nil {
		t.Fatalf("Remove: %v", err)
	}

	second, err := store.Add(threads.Thread, today, "second")
	if err != nil {
		t.Fatalf("Add second: %v", err)
	}
	if second.ID != 1 {
		t.Fatalf("id = %d, want 1", second.ID)
	}
}

func TestCaps(t *testing.T) {
	tests := []struct {
		name  string
		kind  threads.Kind
		limit int
		want  error
	}{
		{"threads", threads.Thread, threads.MaxThreads, threads.ErrTooManyThreads},
		{"pins", threads.Pin, threads.MaxPins, threads.ErrTooManyPins},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store, _ := opened(t)
			for i := range tt.limit {
				if _, err := store.Add(tt.kind, today, fmt.Sprintf("item %d", i)); err != nil {
					t.Fatalf("Add %d: %v", i, err)
				}
			}

			if _, err := store.Add(tt.kind, today, "one too many"); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}

			if _, err := store.Remove(tt.kind, 0, today); err != nil {
				t.Fatalf("Remove: %v", err)
			}
			if _, err := store.Add(tt.kind, today, "room again"); err != nil {
				t.Fatalf("Add after making room: %v", err)
			}
		})
	}
}

func TestAddRejectsBadInput(t *testing.T) {
	store, _ := opened(t)

	tests := []struct {
		name string
		kind threads.Kind
		date string
		text string
		want error
	}{
		{"empty text", threads.Thread, today, "  ", rec.ErrTextEmpty},
		{"multiline text", threads.Thread, today, "a\nb", rec.ErrTextMultiline},
		{"text too long", threads.Thread, today, strings.Repeat("x", 281), rec.ErrTextTooLong},
		{"bad date", threads.Thread, "someday", "valid text", rec.ErrBadDate},
		{"unknown kind", threads.Kind('X'), today, "valid text", threads.ErrBadKind},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := store.Add(tt.kind, tt.date, tt.text); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestParseReference(t *testing.T) {
	tests := []struct {
		in       string
		wantKind threads.Kind
		wantID   int
		wantErr  error
	}{
		{"T0007", threads.Thread, 7, nil},
		{"T7", threads.Thread, 7, nil},
		{"P0003", threads.Pin, 3, nil},
		{"X1", 0, 0, threads.ErrBadReference},
		{"T", 0, 0, threads.ErrBadReference},
		{"Tabc", 0, 0, threads.ErrBadReference},
		{"", 0, 0, threads.ErrBadReference},
	}

	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			kind, id, err := threads.ParseReference(tt.in)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if kind != tt.wantKind || id != tt.wantID {
				t.Fatalf("parsed %v%d, want %v%d", kind, id, tt.wantKind, tt.wantID)
			}
		})
	}
}

func TestATornLastLineIsDropped(t *testing.T) {
	store, dir := opened(t)
	if _, err := store.Add(threads.Thread, today, "survives the crash"); err != nil {
		t.Fatalf("Add: %v", err)
	}

	file, err := os.OpenFile(filepath.Join(dir, threads.FileName), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	if _, err := file.WriteString("+T0001 2026-07-28 half writ"); err != nil {
		t.Fatalf("WriteString: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	state, err := store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if references(state.Threads) != "T0000" {
		t.Fatalf("threads = %s, want only T0000", references(state.Threads))
	}

	if _, err := store.Add(threads.Thread, today, "after the repair"); err != nil {
		t.Fatalf("Add after repair: %v", err)
	}
	state, err = store.Load()
	if err != nil {
		t.Fatalf("Load after repair: %v", err)
	}
	if references(state.Threads) != "T0000,T0001" {
		t.Fatalf("threads = %s, want T0000,T0001", references(state.Threads))
	}
}

func TestReplayRejectsCorruptEvents(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"unknown operation", "?T0001 2026-07-28 text\n"},
		{"unknown kind", "+X0001 2026-07-28 text\n"},
		{"missing date", "+T0001\n"},
		{"bad date", "+T0001 2026-13-40 text\n"},
		{"add without text", "+T0001 2026-07-28\n"},
		{"removal with text", "-T0001 2026-07-28 unexpected\n"},
		{"id not a number", "+Tabc 2026-07-28 text\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store, dir := opened(t)
			if err := os.WriteFile(filepath.Join(dir, threads.FileName), []byte(tt.body), 0o644); err != nil {
				t.Fatalf("WriteFile: %v", err)
			}

			if _, err := store.Load(); !errors.Is(err, threads.ErrCorruptEvent) {
				t.Fatalf("err = %v, want ErrCorruptEvent", err)
			}
		})
	}
}
