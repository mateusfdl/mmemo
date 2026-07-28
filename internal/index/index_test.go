package index_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mateusfdl/mmemo/internal/index"
	"github.com/mateusfdl/mmemo/internal/rec"
)

type corpus struct {
	texts []string
}

func (c *corpus) Slice(lo, hi int) ([]rec.Record, error) {
	if lo < 0 || hi > len(c.texts) || hi < lo {
		return nil, fmt.Errorf("range %d-%d outside 0-%d", lo, hi, len(c.texts))
	}
	out := make([]rec.Record, 0, hi-lo)
	for id := lo; id < hi; id++ {
		out = append(out, rec.Record{ID: id, Date: "2026-07-28", Text: c.texts[id]})
	}
	return out, nil
}

func (c *corpus) Count() int {
	return len(c.texts)
}

func synthetic(count int) *corpus {
	subjects := []string{"deploy", "kernel", "invoice", "meeting", "backup"}
	verbs := []string{"failed", "succeeded", "queued", "retried"}
	texts := make([]string, 0, count)
	for i := range count {
		texts = append(texts, fmt.Sprintf("%s %s on run %d with tenant beta",
			subjects[i%len(subjects)], verbs[i%len(verbs)], i))
	}
	return &corpus{texts: texts}
}

func ids(hits []index.Hit) []int {
	out := make([]int, 0, len(hits))
	for _, hit := range hits {
		out = append(out, hit.ID)
	}
	return out
}

func TestTokens(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain words", "the user prefers Go", "the,user,prefers,go"},
		{"punctuation splits", "deploy_v2, run-3.14!", "deploy,v2,run,3,14"},
		{"digits are terms", "issue 42 closed", "issue,42,closed"},
		{"case folded", "Kubernetes CLUSTER", "kubernetes,cluster"},
		{"accents kept", "café ação", "café,ação"},
		{"empty", "   ", ""},
		{"long token truncated", strings.Repeat("z", 100), strings.Repeat("z", 64)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := strings.Join(index.Tokens(tt.in), ",")
			if got != tt.want {
				t.Fatalf("tokens = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestQueryWithoutAnyIndexUsesTheTail(t *testing.T) {
	source := &corpus{texts: []string{
		"the user prefers Go for command line tools",
		"the user dislikes mocks in tests",
		"deployment runs on kubernetes",
	}}
	subject := index.Open(t.TempDir())

	hits, err := subject.Query(source, source.Count(), []string{"kubernetes"}, 0, source.Count(), 10)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if len(hits) != 1 || hits[0].ID != 2 {
		t.Fatalf("hits = %v, want only #2", ids(hits))
	}
}

func TestQueryRanksTheBestMatchFirst(t *testing.T) {
	source := &corpus{texts: []string{
		"kubernetes is mentioned once here",
		"a note about something else entirely",
		"kubernetes kubernetes cluster kubernetes",
		"the cluster runs fine",
	}}
	subject := index.Open(t.TempDir())

	hits, err := subject.Query(source, source.Count(), []string{"kubernetes", "cluster"}, 0, source.Count(), 10)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if len(hits) != 3 {
		t.Fatalf("hits = %v, want three matches", ids(hits))
	}
	if hits[0].ID != 2 {
		t.Fatalf("best hit = #%d, want #2", hits[0].ID)
	}
	for i := 1; i < len(hits); i++ {
		if hits[i-1].Score < hits[i].Score {
			t.Fatalf("hits are not ordered by score: %v", hits)
		}
	}
}

func TestQueryPrefersTheNewestOnEqualScores(t *testing.T) {
	source := &corpus{texts: []string{
		"identical wording here",
		"identical wording here",
		"unrelated",
	}}
	subject := index.Open(t.TempDir())

	hits, err := subject.Query(source, source.Count(), []string{"identical"}, 0, source.Count(), 10)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if len(hits) != 2 || hits[0].ID != 1 {
		t.Fatalf("hits = %v, want #1 before #0", ids(hits))
	}
}

func TestQueryHonoursTheWantedCount(t *testing.T) {
	source := synthetic(100)
	subject := index.Open(t.TempDir())

	hits, err := subject.Query(source, source.Count(), []string{"deploy"}, 0, source.Count(), 3)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if len(hits) != 3 {
		t.Fatalf("hits = %d, want 3", len(hits))
	}
}

func TestQueryClipsToTheGivenRange(t *testing.T) {
	source := synthetic(100)
	subject := index.Open(t.TempDir())

	hits, err := subject.Query(source, source.Count(), []string{"deploy"}, 20, 40, 100)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if len(hits) == 0 {
		t.Fatal("no hits inside the range")
	}
	for _, hit := range hits {
		if hit.ID < 20 || hit.ID >= 40 {
			t.Fatalf("hit #%d is outside the range 20-39", hit.ID)
		}
	}
}

func TestQueryFindsNothingForAnUnknownTerm(t *testing.T) {
	source := synthetic(50)
	subject := index.Open(t.TempDir())

	hits, err := subject.Query(source, source.Count(), []string{"nonexistentword"}, 0, source.Count(), 10)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if len(hits) != 0 {
		t.Fatalf("hits = %v, want none", ids(hits))
	}
}

func TestBuildDueCoversWholeSegmentsOnly(t *testing.T) {
	source := synthetic(2*index.SegSize + 100)
	dir := t.TempDir()
	subject := index.Open(dir)

	built, err := subject.BuildDue(source, source.Count())
	if err != nil {
		t.Fatalf("BuildDue: %v", err)
	}
	if built != 2 {
		t.Fatalf("built %d segments, want 2", built)
	}

	covered, err := subject.Covered()
	if err != nil {
		t.Fatalf("Covered: %v", err)
	}
	if covered != 2*index.SegSize {
		t.Fatalf("covered = %d, want %d", covered, 2*index.SegSize)
	}

	entries, err := os.ReadDir(filepath.Join(dir, index.DirName))
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("index holds %d files, want 2", len(entries))
	}
}

func TestSegmentBuildIsDeterministic(t *testing.T) {
	source := synthetic(index.SegSize)

	first := t.TempDir()
	if _, err := index.Open(first).BuildDue(source, source.Count()); err != nil {
		t.Fatalf("BuildDue first: %v", err)
	}
	second := t.TempDir()
	if _, err := index.Open(second).BuildDue(source, source.Count()); err != nil {
		t.Fatalf("BuildDue second: %v", err)
	}

	name := filepath.Join(index.DirName, fmt.Sprintf("seg-%08d", 0))
	left, err := os.ReadFile(filepath.Join(first, name))
	if err != nil {
		t.Fatalf("ReadFile first: %v", err)
	}
	right, err := os.ReadFile(filepath.Join(second, name))
	if err != nil {
		t.Fatalf("ReadFile second: %v", err)
	}
	if string(left) != string(right) {
		t.Fatalf("two builds of the same records produced different segments")
	}
}

func TestIndexedResultsMatchTheUnindexedOnes(t *testing.T) {
	source := synthetic(2*index.SegSize + 517)

	unindexed := index.Open(t.TempDir())
	plain, err := unindexed.Query(source, source.Count(), []string{"invoice", "retried"}, 0, source.Count(), 25)
	if err != nil {
		t.Fatalf("Query unindexed: %v", err)
	}

	indexed := index.Open(t.TempDir())
	if _, err := indexed.BuildDue(source, source.Count()); err != nil {
		t.Fatalf("BuildDue: %v", err)
	}
	segmented, err := indexed.Query(source, source.Count(), []string{"invoice", "retried"}, 0, source.Count(), 25)
	if err != nil {
		t.Fatalf("Query indexed: %v", err)
	}

	if len(plain) == 0 {
		t.Fatal("the query matched nothing, so the comparison proves nothing")
	}
	if len(plain) != len(segmented) {
		t.Fatalf("indexed returned %d hits, unindexed %d", len(segmented), len(plain))
	}
	for i := range plain {
		if plain[i] != segmented[i] {
			t.Fatalf("hit %d differs: indexed %+v, unindexed %+v", i, segmented[i], plain[i])
		}
	}
}

func TestRebuildRestoresEverySegment(t *testing.T) {
	source := synthetic(2 * index.SegSize)
	dir := t.TempDir()
	subject := index.Open(dir)
	if _, err := subject.BuildDue(source, source.Count()); err != nil {
		t.Fatalf("BuildDue: %v", err)
	}
	before, err := subject.Query(source, source.Count(), []string{"backup"}, 0, source.Count(), 10)
	if err != nil {
		t.Fatalf("Query before: %v", err)
	}

	if err := os.RemoveAll(filepath.Join(dir, index.DirName)); err != nil {
		t.Fatalf("RemoveAll: %v", err)
	}
	if err := subject.Rebuild(source, source.Count()); err != nil {
		t.Fatalf("Rebuild: %v", err)
	}

	after, err := subject.Query(source, source.Count(), []string{"backup"}, 0, source.Count(), 10)
	if err != nil {
		t.Fatalf("Query after: %v", err)
	}
	if len(before) != len(after) {
		t.Fatalf("rebuild changed the hit count: %d then %d", len(before), len(after))
	}
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("rebuild changed hit %d: %+v then %+v", i, before[i], after[i])
		}
	}
}

func TestQueryRejectsACorruptSegment(t *testing.T) {
	source := synthetic(index.SegSize + 10)
	dir := t.TempDir()
	subject := index.Open(dir)
	if _, err := subject.BuildDue(source, source.Count()); err != nil {
		t.Fatalf("BuildDue: %v", err)
	}

	path := filepath.Join(dir, index.DirName, fmt.Sprintf("seg-%08d", 0))
	file, err := os.OpenFile(path, os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	if _, err := file.WriteAt([]byte("XXXXX"), 0); err != nil {
		t.Fatalf("WriteAt: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	_, err = subject.Query(source, source.Count(), []string{"deploy"}, 0, source.Count(), 10)
	if !errors.Is(err, index.ErrSegmentCorrupt) {
		t.Fatalf("err = %v, want ErrSegmentCorrupt", err)
	}
}

func TestCommonTermsDoNotDrownOutRareOnes(t *testing.T) {
	texts := make([]string, 0, 200)
	for i := range 199 {
		texts = append(texts, fmt.Sprintf("the note number %d", i))
	}
	texts = append(texts, "the rare pangolin appeared")
	source := &corpus{texts: texts}
	subject := index.Open(t.TempDir())

	hits, err := subject.Query(source, source.Count(), []string{"the", "pangolin"}, 0, source.Count(), 5)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if len(hits) != 1 || hits[0].ID != 199 {
		t.Fatalf("hits = %v, want only the rare memory #199", ids(hits))
	}
}
