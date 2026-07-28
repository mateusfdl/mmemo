package cli_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestWakeOnAnEmptyMemory(t *testing.T) {
	dir := initialized(t)

	got := exec(t, dir, "wake")

	want := "No memories yet. Record the first with: mmemo note \"<one line>\"\nYou are awake.\n"
	if got.code != 0 || got.out != want {
		t.Fatalf("code = %d, stdout = %q, want %q", got.code, got.out, want)
	}
}

func TestWakeShowsEverythingWhenItFits(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 5)

	got := exec(t, dir, "wake")

	var want strings.Builder
	for i := range 5 {
		fmt.Fprintf(&want, "#%d 2026-07-28 memory %d\n", i, i)
	}
	want.WriteString("You are awake.\n")
	if got.code != 0 || got.out != want.String() {
		t.Fatalf("code = %d, stdout mismatch\ngot  %q\nwant %q", got.code, got.out, want.String())
	}
}

func TestWakeRefusesUntilTheContextIsCompressed(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 40)

	got := exec(t, dir, "wake", "--lines", "16")

	if got.code != 1 {
		t.Fatalf("code = %d, want 1", got.code)
	}
	want := "Cannot wake: the memory context needs #0-15, which is not compressed yet.\n" +
		"Do the 3 compressions below, then run mmemo wake again.\n\n" +
		napPromptFor("0-15", rawLines(0, 16), "2 compressions remain after this one.\n")
	if got.out != want {
		t.Fatalf("stdout mismatch\ngot  %q\nwant %q", got.out, want)
	}
}

func TestWakeShowsSummariesOnceTheyExist(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 40)
	if got := exec(t, dir, "nap", "0-15", "the first sixteen"); got.code != 0 {
		t.Fatalf("nap 0-15: %q", got.err)
	}
	if got := exec(t, dir, "nap", "16-31", "the second sixteen"); got.code != 0 {
		t.Fatalf("nap 16-31: %q", got.err)
	}

	got := exec(t, dir, "wake", "--lines", "16")

	if got.code != 0 {
		t.Fatalf("code = %d, stderr = %q", got.code, got.err)
	}
	var want strings.Builder
	want.WriteString("#0-15 the first sixteen\n#16-31 the second sixteen\n")
	for i := 32; i < 40; i++ {
		fmt.Fprintf(&want, "#%d 2026-07-28 memory %d\n", i, i)
	}
	want.WriteString("You are awake.\n\n")
	body := "  #0-15 the first sixteen\n  #16-31 the second sixteen\n"
	want.WriteString(napPromptFor("0-31", body, ""))
	if got.out != want.String() {
		t.Fatalf("stdout mismatch\ngot  %q\nwant %q", got.out, want.String())
	}
}

func TestWakePagesLongOutput(t *testing.T) {
	dir := initialized(t)
	long := strings.Repeat("y", 120)
	for i := range 208 {
		if got := exec(t, dir, "note", fmt.Sprintf("%03d %s", i, long)); got.code != 0 {
			t.Fatalf("note %d: %q", i, got.err)
		}
	}

	first := exec(t, dir, "wake")

	if first.code != 0 {
		t.Fatalf("code = %d, stderr = %q", first.code, first.err)
	}
	if !strings.HasPrefix(first.out, "Your memory, part 1 of 2, oldest first (208 memories).\n") {
		t.Fatalf("part 1 header missing: %q", first.out[:80])
	}
	if !strings.HasSuffix(first.out, "Not awake yet. Run: mmemo wake 2@208\n") {
		t.Fatalf("part 1 footer = %q", first.out[len(first.out)-60:])
	}

	second := exec(t, dir, "wake", "2@208")

	if second.code != 0 {
		t.Fatalf("part 2 code = %d, stderr = %q", second.code, second.err)
	}
	if !strings.HasPrefix(second.out, "Your memory, part 2 of 2, oldest first (208 memories).\n") {
		t.Fatalf("part 2 header missing: %q", second.out[:80])
	}
	if !strings.Contains(second.out, "\nYou are awake.\n") {
		t.Fatalf("part 2 never says the read is finished: %q", second.out[len(second.out)-40:])
	}

	body := 0
	for _, line := range strings.Split(first.out+second.out, "\n") {
		if strings.HasPrefix(line, "#") {
			body++
		}
	}
	if body != 208 {
		t.Fatalf("the two parts hold %d memory lines, want 208", body)
	}
}

func TestWakeRejectsBadArguments(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 5)

	tests := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"unknown flag", []string{"wake", "--deep"}, 2},
		{"lines without a value", []string{"wake", "--lines"}, 2},
		{"lines not a number", []string{"wake", "--lines", "many"}, 2},
		{"lines zero", []string{"wake", "--lines", "0"}, 2},
		{"malformed part", []string{"wake", "2"}, 2},
		{"part not a number", []string{"wake", "a@5"}, 2},
		{"snapshot beyond the log", []string{"wake", "1@99"}, 1},
		{"part beyond the output", []string{"wake", "9@5"}, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := exec(t, dir, tt.args...)
			if got.code != tt.wantCode {
				t.Fatalf("code = %d, want %d (stderr %q, stdout %q)", got.code, tt.wantCode, got.err, got.out)
			}
		})
	}
}

func TestWakeShowsPinsAndThreadsInTheirOwnSections(t *testing.T) {
	dir := initialized(t)
	if got := exec(t, dir, "pin", "the user is Matheus"); got.code != 0 {
		t.Fatalf("pin: %q", got.err)
	}
	if got := exec(t, dir, "track", "ship the benchmark suite"); got.code != 0 {
		t.Fatalf("track: %q", got.err)
	}
	noteMany(t, dir, 2)

	got := exec(t, dir, "wake")

	want := "== PINNED ==\n" +
		"P0000 2026-07-28 the user is Matheus\n" +
		"== OPEN THREADS ==\n" +
		"T0001 2026-07-28 ship the benchmark suite\n" +
		"== MEMORY ==\n" +
		"#0 2026-07-28 memory 0\n" +
		"#1 2026-07-28 memory 1\n" +
		"You are awake.\n"
	if got.code != 0 || got.out != want {
		t.Fatalf("code = %d, stdout mismatch\ngot  %q\nwant %q", got.code, got.out, want)
	}
}

func TestWakeShowsPinsBeforeAnyMemoryExists(t *testing.T) {
	dir := initialized(t)
	if got := exec(t, dir, "pin", "the user is Matheus"); got.code != 0 {
		t.Fatalf("pin: %q", got.err)
	}

	got := exec(t, dir, "wake")

	want := "== PINNED ==\n" +
		"P0000 2026-07-28 the user is Matheus\n" +
		"== MEMORY ==\n" +
		"No memories yet. Record the first with: mmemo note \"<one line>\"\n" +
		"You are awake.\n"
	if got.out != want {
		t.Fatalf("stdout mismatch\ngot  %q\nwant %q", got.out, want)
	}
}

func TestPinsAndThreadsNeverCrowdOutTheMemorySection(t *testing.T) {
	dir := initialized(t)
	for i := range 4 {
		if got := exec(t, dir, "pin", fmt.Sprintf("core fact %d", i)); got.code != 0 {
			t.Fatalf("pin %d: %q", i, got.err)
		}
		if got := exec(t, dir, "track", fmt.Sprintf("commitment %d", i)); got.code != 0 {
			t.Fatalf("track %d: %q", i, got.err)
		}
	}
	noteMany(t, dir, 40)
	if got := exec(t, dir, "nap", "0-15", "the first sixteen"); got.code != 0 {
		t.Fatalf("nap: %q", got.err)
	}
	if got := exec(t, dir, "nap", "16-31", "the second sixteen"); got.code != 0 {
		t.Fatalf("nap: %q", got.err)
	}
	if got := exec(t, dir, "nap", "0-31", "the first thirty two"); got.code != 0 {
		t.Fatalf("nap: %q", got.err)
	}

	got := exec(t, dir, "wake", "--lines", "20")

	if got.code != 0 {
		t.Fatalf("code = %d, stderr = %q", got.code, got.err)
	}
	body := strings.Split(strings.TrimSuffix(got.out, "\n"), "\n")
	pins, commitments, memories := 0, 0, 0
	for _, line := range body {
		switch {
		case strings.HasPrefix(line, "P"):
			pins++
		case strings.HasPrefix(line, "T"):
			commitments++
		case strings.HasPrefix(line, "#"):
			memories++
		}
	}
	if pins != 4 || commitments != 4 {
		t.Fatalf("pins = %d, threads = %d, want 4 and 4", pins, commitments)
	}
	if memories == 0 {
		t.Fatal("the memory section was crowded out entirely")
	}
	if pins+commitments+memories > 20 {
		t.Fatalf("%d content lines exceed the budget of 20", pins+commitments+memories)
	}
}
