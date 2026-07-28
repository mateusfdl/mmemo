package cli_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestNoteAsksForACompressionWhenOneComesDue(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 15)

	got := exec(t, dir, "note", "memory 15")

	want := "Saved as #15 on 2026-07-28.\n\n" + napPromptFor("0-15", rawLines(0, 16), "")
	if got.code != 0 {
		t.Fatalf("code = %d, stderr = %q", got.code, got.err)
	}
	if got.out != want {
		t.Fatalf("stdout mismatch\ngot  %q\nwant %q", got.out, want)
	}
}

func TestNoteStaysQuietUntilABlockIsComplete(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 14)

	got := exec(t, dir, "note", "memory 14")

	if got.out != "Saved as #14 on 2026-07-28.\n" {
		t.Fatalf("stdout = %q", got.out)
	}
}

func TestNapWithoutArgumentsShowsTheNextCompression(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 16)

	got := exec(t, dir, "nap")

	want := napPromptFor("0-15", rawLines(0, 16), "")
	if got.code != 0 || got.out != want {
		t.Fatalf("code = %d, stdout mismatch\ngot  %q\nwant %q", got.code, got.out, want)
	}
}

func TestNapOnAnEmptyQueue(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 3)

	got := exec(t, dir, "nap")

	if got.code != 0 || got.out != "Nothing left to compress.\n" {
		t.Fatalf("code = %d, stdout = %q", got.code, got.out)
	}
}

func TestNapSavesASummary(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 16)

	got := exec(t, dir, "nap", "0-15", "the first sixteen memories")

	if got.code != 0 {
		t.Fatalf("code = %d, stderr = %q", got.code, got.err)
	}
	if got.out != "0-15 saved.\nNothing left to compress.\n" {
		t.Fatalf("stdout = %q", got.out)
	}

	zoomed := exec(t, dir, "zoom", "0-31")
	if !strings.Contains(zoomed.out, "#0-15 the first sixteen memories\n") {
		t.Fatalf("zoom after nap = %q", zoomed.out)
	}
}

func TestNapChainsToTheNextCompression(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 32)

	got := exec(t, dir, "nap", "0-15", "the first sixteen")

	want := "0-15 saved.\n\n" + napPromptFor("16-31", rawLines(16, 32), "1 compression remains after this one.\n")
	if got.code != 0 || got.out != want {
		t.Fatalf("code = %d, stdout mismatch\ngot  %q\nwant %q", got.code, got.out, want)
	}
}

func TestNapCompressesSummariesAboveTheFloor(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 32)

	if got := exec(t, dir, "nap", "0-15", "the first sixteen"); got.code != 0 {
		t.Fatalf("first nap: %q", got.err)
	}
	if got := exec(t, dir, "nap", "16-31", "the second sixteen"); got.code != 0 {
		t.Fatalf("second nap: %q", got.err)
	}

	got := exec(t, dir, "nap")

	body := "  #0-15 the first sixteen\n  #16-31 the second sixteen\n"
	want := napPromptFor("0-31", body, "")
	if got.out != want {
		t.Fatalf("stdout mismatch\ngot  %q\nwant %q", got.out, want)
	}
}

func TestNapRejectsTheWrongBlock(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 32)

	got := exec(t, dir, "nap", "16-31", "out of turn")

	if got.code != 1 {
		t.Fatalf("code = %d, want 1", got.code)
	}
	want := "mmemo: block 16-31: blocks are compressed in order\nThe next one is 0-15. Run: mmemo nap\n"
	if got.err != want {
		t.Fatalf("stderr = %q, want %q", got.err, want)
	}
}

func TestNapOnASettledBlock(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 32)
	if got := exec(t, dir, "nap", "0-15", "the first sixteen"); got.code != 0 {
		t.Fatalf("nap: %q", got.err)
	}

	got := exec(t, dir, "nap", "0-15", "again")

	if got.code != 0 {
		t.Fatalf("code = %d, stderr = %q", got.code, got.err)
	}
	if !strings.HasPrefix(got.out, "0-15 is already settled.\n") {
		t.Fatalf("stdout = %q", got.out)
	}
}

func TestNapRejectsBadArguments(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 16)

	tests := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing summary", []string{"nap", "0-15"}, 2},
		{"too many arguments", []string{"nap", "0-15", "a", "b"}, 2},
		{"not a block", []string{"nap", "0-2", "summary"}, 1},
		{"empty summary", []string{"nap", "0-15", "   "}, 1},
		{"summary too long", []string{"nap", "0-15", strings.Repeat("x", 281)}, 1},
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

func TestZoomOpensRawMemories(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 16)

	got := exec(t, dir, "zoom", "0-15")

	var want strings.Builder
	for i := range 16 {
		fmt.Fprintf(&want, "#%d 2026-07-28 memory %d\n", i, i)
	}
	if got.code != 0 || got.out != want.String() {
		t.Fatalf("code = %d, stdout mismatch\ngot  %q\nwant %q", got.code, got.out, want.String())
	}
}

func TestZoomShowsUncompressedHalves(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 32)

	got := exec(t, dir, "zoom", "0-31")

	want := "#0-15 not compressed yet\n#16-31 not compressed yet\n"
	if got.out != want {
		t.Fatalf("stdout = %q, want %q", got.out, want)
	}
}

func TestZoomStopsAtTheEndOfTheLog(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 20)

	got := exec(t, dir, "zoom", "16-31")

	want := ""
	for i := 16; i < 20; i++ {
		want += fmt.Sprintf("#%d 2026-07-28 memory %d\n", i, i)
	}
	if got.out != want {
		t.Fatalf("stdout = %q, want %q", got.out, want)
	}
}

func TestZoomRejectsBadArguments(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 16)

	tests := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"no block", []string{"zoom"}, 2},
		{"not a block", []string{"zoom", "0-2"}, 1},
		{"beyond the log", []string{"zoom", "64-127"}, 1},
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

func TestForgetDropsASummaryAndAsksForARebuild(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 32)
	for _, block := range [][2]string{{"0-15", "the first sixteen"}, {"16-31", "the second sixteen"}} {
		if got := exec(t, dir, "nap", block[0], block[1]); got.code != 0 {
			t.Fatalf("nap %s: %q", block[0], got.err)
		}
	}
	if got := exec(t, dir, "nap", "0-31", "all thirty two"); got.code != 0 {
		t.Fatalf("nap 0-31: %q", got.err)
	}

	got := exec(t, dir, "forget", "0-15")

	if got.code != 0 {
		t.Fatalf("code = %d, stderr = %q", got.code, got.err)
	}
	want := "Forgot 3 summaries, from 0-15 up. Run: mmemo nap\n"
	if got.out != want {
		t.Fatalf("stdout = %q, want %q", got.out, want)
	}

	after := exec(t, dir, "nap")
	if !strings.HasPrefix(after.out, "Compress memories #0-15 ") {
		t.Fatalf("nap after forget = %q", after.out)
	}
}

func TestForgetRejectsAMissingSummary(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 32)

	got := exec(t, dir, "forget", "0-15")

	if got.code != 1 {
		t.Fatalf("code = %d, want 1", got.code)
	}
	if !strings.Contains(got.err, "no summary for that block") {
		t.Fatalf("stderr = %q", got.err)
	}
}

func TestNapRejectsAnInventedNumber(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 16)

	got := exec(t, dir, "nap", "0-15", "sixteen memories about the 2019 rewrite")

	if got.code != 1 {
		t.Fatalf("code = %d, want 1", got.code)
	}
	want := "mmemo: 2019 does not appear in what you were shown: a summary must invent nothing\n" +
		"Rewrite the line from the text above, or repeat with --force if the figure is a deliberate total.\n"
	if got.err != want {
		t.Fatalf("stderr = %q, want %q", got.err, want)
	}

	pending := exec(t, dir, "nap")
	if !strings.HasPrefix(pending.out, "Compress memories #0-15 ") {
		t.Fatalf("the block was settled despite the rejection: %q", pending.out)
	}
}

func TestNapAcceptsNumbersCopiedFromTheSource(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 16)

	got := exec(t, dir, "nap", "0-15", "memories 0 to 15 recorded on 2026-07-28")

	if got.code != 0 {
		t.Fatalf("code = %d, stderr = %q", got.code, got.err)
	}
	if !strings.HasPrefix(got.out, "0-15 saved.\n") {
		t.Fatalf("stdout = %q", got.out)
	}
	if strings.Contains(got.out, "Warning") {
		t.Fatalf("a faithful summary was flagged: %q", got.out)
	}
}

func TestNapForceAcceptsADeliberateTotal(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 16)

	got := exec(t, dir, "nap", "0-15", "the 2019 rewrite is unrelated", "--force")

	if got.code != 0 {
		t.Fatalf("code = %d, stderr = %q", got.code, got.err)
	}
	if !strings.Contains(got.out, "Warning: 2019 does not appear") {
		t.Fatalf("stdout = %q, want a warning", got.out)
	}
}

func TestNapWarnsAboutAnInventedName(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 16)

	got := exec(t, dir, "nap", "0-15", "sixteen notes written by Fernanda")

	if got.code != 0 {
		t.Fatalf("code = %d, stderr = %q", got.code, got.err)
	}
	want := "0-15 saved.\nWarning: Fernanda does not appear in what you were shown. " +
		"Review it later with: mmemo audit\nNothing left to compress.\n"
	if got.out != want {
		t.Fatalf("stdout = %q, want %q", got.out, want)
	}
}

func TestAuditOnAFreshMemory(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 5)

	got := exec(t, dir, "audit")

	if got.code != 0 || got.out != "Every summary has been reviewed.\n" {
		t.Fatalf("code = %d, stdout = %q", got.code, got.out)
	}
}

func TestAuditShowsWarnedSummariesFirst(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 32)
	if got := exec(t, dir, "nap", "0-15", "the first sixteen memories"); got.code != 0 {
		t.Fatalf("nap 0-15: %q", got.err)
	}
	if got := exec(t, dir, "nap", "16-31", "sixteen more written by Fernanda"); got.code != 0 {
		t.Fatalf("nap 16-31: %q", got.err)
	}
	if got := exec(t, dir, "nap", "0-31", "thirty two memories in all"); got.code != 0 {
		t.Fatalf("nap 0-31: %q", got.err)
	}

	got := exec(t, dir, "audit", "-n", "1")

	if got.code != 0 {
		t.Fatalf("code = %d, stderr = %q", got.code, got.err)
	}
	if !strings.HasPrefix(got.out, "Check 1 summary against the memories they were built from.\n") {
		t.Fatalf("stdout = %q", got.out)
	}
	if !strings.Contains(got.out, "#16-31 sixteen more written by Fernanda\n") {
		t.Fatalf("the warned summary was not shown first: %q", got.out)
	}
	if !strings.Contains(got.out, "This one was saved with a warning.\n") {
		t.Fatalf("the warning was not reported: %q", got.out)
	}
	if !strings.Contains(got.out, "  #16 2026-07-28 memory 16\n") {
		t.Fatalf("the source memories were not shown: %q", got.out)
	}
	if !strings.Contains(got.out, "Keep it: mmemo audit ok 16-31\nRewrite it: mmemo forget 16-31\n") {
		t.Fatalf("the instructions are missing: %q", got.out)
	}
}

func TestAuditPrefersTheCoarsestUnreviewedSummaries(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 32)
	for _, nap := range [][2]string{{"0-15", "the first sixteen"}, {"16-31", "the second sixteen"}, {"0-31", "all thirty two"}} {
		if got := exec(t, dir, "nap", nap[0], nap[1]); got.code != 0 {
			t.Fatalf("nap %s: %q", nap[0], got.err)
		}
	}

	got := exec(t, dir, "audit", "-n", "1")

	if !strings.Contains(got.out, "#0-31 all thirty two\n") {
		t.Fatalf("the widest summary was not shown first: %q", got.out)
	}
}

func TestAuditOkConfirmsAndRemovesFromTheQueue(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 16)
	if got := exec(t, dir, "nap", "0-15", "the first sixteen"); got.code != 0 {
		t.Fatalf("nap: %q", got.err)
	}

	confirmed := exec(t, dir, "audit", "ok", "0-15")
	if confirmed.code != 0 || confirmed.out != "0-15 confirmed.\n" {
		t.Fatalf("code = %d, stdout = %q", confirmed.code, confirmed.out)
	}

	after := exec(t, dir, "audit")
	if after.out != "Every summary has been reviewed.\n" {
		t.Fatalf("audit after confirming = %q", after.out)
	}

	stats := exec(t, dir, "stats")
	if !strings.Contains(stats.out, "summaries: 1 (0 unreviewed, 0 warned, 1 confirmed)\n") {
		t.Fatalf("stats = %q", stats.out)
	}
}

func TestAuditRejectsBadArguments(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 16)

	tests := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"unknown flag", []string{"audit", "--all"}, 2},
		{"count not a number", []string{"audit", "-n", "lots"}, 2},
		{"ok without a block", []string{"audit", "ok"}, 2},
		{"ok with a bad block", []string{"audit", "ok", "0-2"}, 1},
		{"ok on a missing summary", []string{"audit", "ok", "0-15"}, 1},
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
