package cli_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mateusfdl/mmemo/internal/cli"
	"github.com/mateusfdl/mmemo/internal/clock"
	"github.com/mateusfdl/mmemo/internal/rec"
)

const today = "2026-07-28"

type run struct {
	code int
	out  string
	err  string
}

func exec(t *testing.T, dir string, args ...string) run {
	t.Helper()
	var out, errOut bytes.Buffer
	code := cli.New(dir, clock.Fixed(today), &out, &errOut).Run(args)
	return run{code: code, out: out.String(), err: errOut.String()}
}

func initialized(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "memory")
	if got := exec(t, dir, "init"); got.code != 0 {
		t.Fatalf("init failed: code %d, err %q", got.code, got.err)
	}
	return dir
}

func TestInitCreatesTheStoreAndPrintsThePrompt(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "memory")

	got := exec(t, dir, "init")

	want := "Created " + dir + ": this machine's memory, one identity, forever.\n\n" +
		"Paste this at the top of your agent instructions (AGENTS.md or CLAUDE.md):\n\n" +
		cli.PromptBlock
	if got.code != 0 {
		t.Fatalf("code = %d, want 0 (stderr %q)", got.code, got.err)
	}
	if got.out != want {
		t.Fatalf("stdout mismatch\ngot  %q\nwant %q", got.out, want)
	}
	if got.err != "" {
		t.Fatalf("stderr = %q, want empty", got.err)
	}
}

func TestInitOnAnExistingStoreReportsTheCount(t *testing.T) {
	dir := initialized(t)
	if got := exec(t, dir, "note", "remembered thing"); got.code != 0 {
		t.Fatalf("note failed: %q", got.err)
	}

	got := exec(t, dir, "init")

	want := "Found " + dir + ": 1 memory.\n\n" +
		"Paste this at the top of your agent instructions (AGENTS.md or CLAUDE.md):\n\n" +
		cli.PromptBlock
	if got.code != 0 || got.out != want {
		t.Fatalf("code = %d, stdout = %q, want 0 and %q", got.code, got.out, want)
	}
}

func TestInitPluralizesTheCount(t *testing.T) {
	dir := initialized(t)
	for _, text := range []string{"one", "two"} {
		if got := exec(t, dir, "note", text); got.code != 0 {
			t.Fatalf("note %q failed: %q", text, got.err)
		}
	}

	got := exec(t, dir, "init")

	if !strings.HasPrefix(got.out, "Found "+dir+": 2 memories.\n") {
		t.Fatalf("stdout = %q", got.out)
	}
}

func TestNoteRecordsAMemory(t *testing.T) {
	dir := initialized(t)

	got := exec(t, dir, "note", "  the user prefers Go  ")

	if got.code != 0 {
		t.Fatalf("code = %d, stderr = %q", got.code, got.err)
	}
	if got.out != "Saved as #0 on 2026-07-28.\n" {
		t.Fatalf("stdout = %q", got.out)
	}

	second := exec(t, dir, "note", "and dislikes mocks")
	if second.out != "Saved as #1 on 2026-07-28.\n" {
		t.Fatalf("second stdout = %q", second.out)
	}
}

func TestNoteMarksSalience(t *testing.T) {
	dir := initialized(t)

	got := exec(t, dir, "note", "-s", "the user is Matheus")

	if got.code != 0 {
		t.Fatalf("code = %d, stderr = %q", got.code, got.err)
	}
	if got.out != "Saved as #0 on 2026-07-28 (salient).\n" {
		t.Fatalf("stdout = %q", got.out)
	}
}

func TestNoteReportsTheStoredDateWhenTheClockWentBackwards(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "memory")
	var out, errOut bytes.Buffer
	future := cli.New(dir, clock.Fixed("2026-08-10"), &out, &errOut)
	if code := future.Run([]string{"init"}); code != 0 {
		t.Fatalf("init: %q", errOut.String())
	}
	if code := future.Run([]string{"note", "written in the future"}); code != 0 {
		t.Fatalf("note: %q", errOut.String())
	}

	got := exec(t, dir, "note", "written after a clock skew")

	if got.out != "Saved as #1 on 2026-08-10.\n" {
		t.Fatalf("stdout = %q, want the clamped date", got.out)
	}
}

func TestNoteRejectsBadInput(t *testing.T) {
	dir := initialized(t)

	tests := []struct {
		name     string
		args     []string
		wantCode int
		wantErr  string
	}{
		{"no text", []string{"note"}, 2, "usage: mmemo note [-s] \"<one line, at most 280 bytes>\"\n"},
		{"two arguments", []string{"note", "a", "b"}, 2, "usage: mmemo note [-s] \"<one line, at most 280 bytes>\"\n"},
		{"unknown flag", []string{"note", "-x", "a"}, 2, "mmemo: unknown flag for note: -x\n"},
		{"empty text", []string{"note", "   "}, 1, "mmemo: a memory needs text\n"},
		{"multiline", []string{"note", "a\nb"}, 1, "mmemo: a memory is one line\n"},
		{"too long", []string{"note", strings.Repeat("x", 281)}, 1, "mmemo: 281 bytes: a memory holds at most 280 bytes\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := exec(t, dir, tt.args...)
			if got.code != tt.wantCode {
				t.Fatalf("code = %d, want %d", got.code, tt.wantCode)
			}
			if got.err != tt.wantErr {
				t.Fatalf("stderr = %q, want %q", got.err, tt.wantErr)
			}
			if got.out != "" {
				t.Fatalf("stdout = %q, want empty", got.out)
			}
		})
	}
}

func TestCommandsRefuseAnUninitializedStore(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "memory")

	got := exec(t, dir, "note", "nowhere to put this")

	if got.code != 1 {
		t.Fatalf("code = %d, want 1", got.code)
	}
	want := "mmemo: " + dir + ": no memory here\nTo create one, run: mmemo init\n"
	if got.err != want {
		t.Fatalf("stderr = %q, want %q", got.err, want)
	}
}

func TestUsageErrors(t *testing.T) {
	dir := initialized(t)

	tests := []struct {
		name string
		args []string
	}{
		{"no command", nil},
		{"unknown command", []string{"sleep"}},
		{"init takes no arguments", []string{"init", "extra"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := exec(t, dir, tt.args...)
			if got.code != 2 {
				t.Fatalf("code = %d, want 2", got.code)
			}
			if !strings.Contains(got.err, "usage: mmemo <command>") {
				t.Fatalf("stderr = %q, want the usage text", got.err)
			}
		})
	}
}

func TestVerifyReportsAnIntactChain(t *testing.T) {
	dir := initialized(t)
	for _, text := range []string{"one", "two", "three"} {
		if got := exec(t, dir, "note", text); got.code != 0 {
			t.Fatalf("note %q: %q", text, got.err)
		}
	}

	got := exec(t, dir, "verify")

	if got.code != 0 {
		t.Fatalf("code = %d, stderr = %q", got.code, got.err)
	}
	if got.out != "Verified 3 memories from #0. The chain is intact.\n" {
		t.Fatalf("stdout = %q", got.out)
	}
}

func TestVerifyFromAnAnchor(t *testing.T) {
	dir := initialized(t)
	for _, text := range []string{"one", "two", "three"} {
		if got := exec(t, dir, "note", text); got.code != 0 {
			t.Fatalf("note %q: %q", text, got.err)
		}
	}

	got := exec(t, dir, "verify", "--from", "2")

	if got.code != 0 {
		t.Fatalf("code = %d, stderr = %q", got.code, got.err)
	}
	if got.out != "Verified 1 memory from #2. The chain is intact.\n" {
		t.Fatalf("stdout = %q", got.out)
	}
}

func TestVerifyOnAnEmptyStore(t *testing.T) {
	dir := initialized(t)

	got := exec(t, dir, "verify")

	if got.code != 0 || got.out != "Verified 0 memories from #0. The chain is intact.\n" {
		t.Fatalf("code = %d, stdout = %q", got.code, got.out)
	}
}

func TestVerifyDetectsCorruption(t *testing.T) {
	dir := initialized(t)
	for _, text := range []string{"one", "two", "three"} {
		if got := exec(t, dir, "note", text); got.code != 0 {
			t.Fatalf("note %q: %q", text, got.err)
		}
	}

	file, err := os.OpenFile(filepath.Join(dir, "LOG"), os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	if _, err := file.WriteAt([]byte("X"), rec.Offset(1)+40); err != nil {
		t.Fatalf("WriteAt: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	got := exec(t, dir, "verify")

	if got.code != 1 {
		t.Fatalf("code = %d, want 1", got.code)
	}
	if got.err != "mmemo: #1: chain hash mismatch\n" {
		t.Fatalf("stderr = %q", got.err)
	}
}

func TestVerifyRejectsBadArguments(t *testing.T) {
	dir := initialized(t)

	tests := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing value", []string{"verify", "--from"}, 2},
		{"not a number", []string{"verify", "--from", "x"}, 2},
		{"unknown flag", []string{"verify", "--deep"}, 2},
		{"stray argument", []string{"verify", "3"}, 2},
		{"anchor past the end", []string{"verify", "--from", "9"}, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := exec(t, dir, tt.args...)
			if got.code != tt.wantCode {
				t.Fatalf("code = %d, want %d (stderr %q)", got.code, tt.wantCode, got.err)
			}
		})
	}
}

func TestStatsReportsTheStore(t *testing.T) {
	dir := initialized(t)

	empty := exec(t, dir, "stats")
	if empty.code != 0 || empty.out != "memories: 0\nsummaries: 0 (0 unreviewed, 0 warned, 0 confirmed)\nthreads:  0 open\npins:     0\n" {
		t.Fatalf("empty stats: code = %d, stdout = %q", empty.code, empty.out)
	}

	for _, text := range []string{"one", "two"} {
		if got := exec(t, dir, "note", text); got.code != 0 {
			t.Fatalf("note %q: %q", text, got.err)
		}
	}

	got := exec(t, dir, "stats")

	want := "memories: 2\nnewest:   #1 on 2026-07-28\nindexed:  0 of 2\n" +
		"summaries: 0 (0 unreviewed, 0 warned, 0 confirmed)\nthreads:  0 open\npins:     0\n"
	if got.code != 0 || got.out != want {
		t.Fatalf("code = %d, stdout = %q, want %q", got.code, got.out, want)
	}
}

func noteMany(t *testing.T, dir string, count int) {
	t.Helper()
	for i := range count {
		if got := exec(t, dir, "note", fmt.Sprintf("memory %d", i)); got.code != 0 {
			t.Fatalf("note %d: %q", i, got.err)
		}
	}
}

func rawLines(lo, hi int) string {
	var b strings.Builder
	for i := lo; i < hi; i++ {
		fmt.Fprintf(&b, "  #%d 2026-07-28 memory %d\n", i, i)
	}
	return b.String()
}

func napPromptFor(block, body string, remaining string) string {
	return "Compress memories #" + block + " into one line of at most 280 bytes.\n" +
		"Keep what has lasting effect, drop what does not. Invent nothing.\n\n" +
		body + "\n" + remaining +
		"Run: mmemo nap " + block + " \"<your line>\"\n"
}

func TestPromptPrintsOnlyTheAgentBlock(t *testing.T) {
	dir := initialized(t)

	got := exec(t, dir, "prompt")

	if got.code != 0 {
		t.Fatalf("code = %d, stderr = %q", got.code, got.err)
	}
	if got.out != cli.PromptBlock {
		t.Fatalf("stdout mismatch\ngot  %q\nwant %q", got.out, cli.PromptBlock)
	}
}

func TestPromptWorksWithoutAStore(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "memory")

	got := exec(t, dir, "prompt")

	if got.code != 0 || got.out != cli.PromptBlock {
		t.Fatalf("code = %d, stdout = %q", got.code, got.out)
	}
}

func TestPromptRejectsUnknownArguments(t *testing.T) {
	dir := initialized(t)

	got := exec(t, dir, "prompt", "extra")

	if got.code != 2 {
		t.Fatalf("code = %d, want 2", got.code)
	}
}

func TestPromptAwakeReplacesTheWakeRule(t *testing.T) {
	dir := initialized(t)

	got := exec(t, dir, "prompt", "--awake")

	if got.code != 0 {
		t.Fatalf("code = %d, stderr = %q", got.code, got.err)
	}
	if got.out != cli.AwakePromptBlock {
		t.Fatalf("stdout mismatch\ngot  %q\nwant %q", got.out, cli.AwakePromptBlock)
	}
	if strings.Contains(got.out, "run mmemo wake, and do") {
		t.Fatalf("the awake block still tells the agent to wake itself: %q", got.out)
	}
	if !strings.Contains(got.out, "already in context below") {
		t.Fatalf("the awake block is missing its replacement rule: %q", got.out)
	}
	if !strings.Contains(got.out, `mmemo note "one plain line`) {
		t.Fatalf("the awake block lost the shared rules: %q", got.out)
	}
}
