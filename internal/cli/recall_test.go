package cli_test

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mateusfdl/mmemo/internal/cli"
	"github.com/mateusfdl/mmemo/internal/clock"
)

func TestRecallFindsMatchingMemories(t *testing.T) {
	dir := initialized(t)
	for _, text := range []string{
		"the user prefers Go for CLI tools",
		"the user dislikes mocks in tests",
		"deployment runs on Kubernetes",
	} {
		if got := exec(t, dir, "note", text); got.code != 0 {
			t.Fatalf("note: %q", got.err)
		}
	}

	got := exec(t, dir, "recall", "--regex", "user")

	want := "#0 2026-07-28 the user prefers Go for CLI tools\n" +
		"#1 2026-07-28 the user dislikes mocks in tests\n" +
		"2 matches.\n"
	if got.code != 0 || got.out != want {
		t.Fatalf("code = %d, stdout = %q, want %q", got.code, got.out, want)
	}
}

func TestRecallIsCaseInsensitive(t *testing.T) {
	dir := initialized(t)
	if got := exec(t, dir, "note", "Kubernetes runs the cluster"); got.code != 0 {
		t.Fatalf("note: %q", got.err)
	}

	got := exec(t, dir, "recall", "--regex", "kubernetes")

	if !strings.Contains(got.out, "Kubernetes runs the cluster") {
		t.Fatalf("stdout = %q", got.out)
	}
}

func TestRecallReportsNoMatch(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 3)

	got := exec(t, dir, "recall", "--regex", "nothing like this")

	if got.code != 0 || got.out != "No match.\n" {
		t.Fatalf("code = %d, stdout = %q", got.code, got.out)
	}
}

func TestRecallKeepsTheNewestMatches(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 10)

	got := exec(t, dir, "recall", "-n", "3", "--regex", "memory")

	want := "#7 2026-07-28 memory 7\n#8 2026-07-28 memory 8\n#9 2026-07-28 memory 9\n" +
		"Newest 3 of 10 matches. Narrow the search.\n"
	if got.code != 0 || got.out != want {
		t.Fatalf("code = %d, stdout = %q, want %q", got.code, got.out, want)
	}
}

func TestRecallWithinADateRange(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "memory")
	var out, errOut bytes.Buffer
	for _, day := range []string{"2026-01-10", "2026-05-20", "2026-09-30"} {
		agent := cli.New(dir, clock.Fixed(day), &out, &errOut)
		if day == "2026-01-10" {
			if code := agent.Run([]string{"init"}); code != 0 {
				t.Fatalf("init: %q", errOut.String())
			}
		}
		if code := agent.Run([]string{"note", "milestone on " + day}); code != 0 {
			t.Fatalf("note %s: %q", day, errOut.String())
		}
	}

	got := exec(t, dir, "recall", "--since", "2026-05-01", "--until", "2026-05-31", "--regex", "milestone")

	want := "#1 2026-05-20 milestone on 2026-05-20\n1 match.\n"
	if got.code != 0 || got.out != want {
		t.Fatalf("code = %d, stdout = %q, want %q", got.code, got.out, want)
	}
}

func TestRecallRejectsBadArguments(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 3)

	tests := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"no pattern", []string{"recall"}, 2},
		{"terms and a pattern together", []string{"recall", "memory", "--regex", "x"}, 2},
		{"unknown flag", []string{"recall", "--fuzzy", "x"}, 2},
		{"count without a value", []string{"recall", "-n"}, 2},
		{"count not a number", []string{"recall", "-n", "many", "--regex", "x"}, 2},
		{"bad regex", []string{"recall", "--regex", "([unclosed"}, 1},
		{"bad since date", []string{"recall", "--since", "yesterday", "--regex", "x"}, 1},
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

func TestRecallRanksByRelevance(t *testing.T) {
	dir := initialized(t)
	for _, text := range []string{
		"the kubernetes cluster needs a new node pool",
		"a note about invoices and nothing else",
		"kubernetes kubernetes kubernetes everywhere in the cluster",
	} {
		if got := exec(t, dir, "note", text); got.code != 0 {
			t.Fatalf("note: %q", got.err)
		}
	}

	got := exec(t, dir, "recall", "kubernetes", "cluster")

	want := "#2 2026-07-28 kubernetes kubernetes kubernetes everywhere in the cluster\n" +
		"#0 2026-07-28 the kubernetes cluster needs a new node pool\n" +
		"2 matches, best first.\n"
	if got.code != 0 || got.out != want {
		t.Fatalf("code = %d, stdout = %q, want %q", got.code, got.out, want)
	}
}

func TestRecallByTermsReportsNoMatch(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 3)

	got := exec(t, dir, "recall", "pangolin")

	if got.code != 0 || got.out != "No match.\n" {
		t.Fatalf("code = %d, stdout = %q", got.code, got.out)
	}
}

func TestRecallByTermsIsCaseAndPunctuationInsensitive(t *testing.T) {
	dir := initialized(t)
	if got := exec(t, dir, "note", "the deploy_v2 pipeline runs on Fridays"); got.code != 0 {
		t.Fatalf("note: %q", got.err)
	}

	got := exec(t, dir, "recall", "DEPLOY")

	if !strings.Contains(got.out, "deploy_v2 pipeline") {
		t.Fatalf("stdout = %q", got.out)
	}
}

func TestRecallByTermsHonoursTheCountAndRange(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 12)

	capped := exec(t, dir, "recall", "-n", "4", "memory")

	if capped.code != 0 {
		t.Fatalf("code = %d, stderr = %q", capped.code, capped.err)
	}
	if strings.Count(capped.out, "\n") != 5 {
		t.Fatalf("stdout = %q, want four memories and a summary line", capped.out)
	}
	if !strings.HasSuffix(capped.out, "Top 4, best first. Raise -n or add terms for more.\n") {
		t.Fatalf("summary line = %q", capped.out)
	}
}

func TestReindexRebuildsFromTheLog(t *testing.T) {
	dir := initialized(t)
	noteMany(t, dir, 5)

	got := exec(t, dir, "reindex")

	if got.code != 0 {
		t.Fatalf("code = %d, stderr = %q", got.code, got.err)
	}
	if got.out != "Rebuilt the search index over 5 memories.\n" {
		t.Fatalf("stdout = %q", got.out)
	}

	after := exec(t, dir, "recall", "memory")
	if !strings.Contains(after.out, "best first") {
		t.Fatalf("recall after reindex = %q", after.out)
	}
}
