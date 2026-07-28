package wake_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/mateusfdl/mmemo/internal/rec"
	"github.com/mateusfdl/mmemo/internal/tree"
	"github.com/mateusfdl/mmemo/internal/wake"
)

type fakeRecords struct {
	total int
	calls int
}

func (f *fakeRecords) Slice(lo, hi int) ([]rec.Record, error) {
	f.calls++
	if lo < 0 || hi > f.total || hi < lo {
		return nil, fmt.Errorf("range %d-%d outside 0-%d", lo, hi, f.total)
	}
	out := make([]rec.Record, 0, hi-lo)
	for id := lo; id < hi; id++ {
		out = append(out, rec.Record{ID: id, Date: "2026-07-28", Text: fmt.Sprintf("memory %d", id)})
	}
	return out, nil
}

type fakeSummaries struct {
	nodes map[tree.Block]tree.Node
}

func (f *fakeSummaries) Get(block tree.Block) (tree.Node, error) {
	node, ok := f.nodes[block]
	if !ok {
		return tree.Node{}, fmt.Errorf("block %s: %w", block, tree.ErrNoSummary)
	}
	return node, nil
}

func summariesFor(total int, salient map[tree.Block]bool) *fakeSummaries {
	nodes := map[tree.Block]tree.Node{}
	for size := tree.MinBlock; size <= total; size *= 2 {
		for lo := 0; lo+size <= total; lo += size {
			block := tree.Block{Lo: lo, Hi: lo + size}
			nodes[block] = tree.Node{
				Block:   block,
				Flag:    tree.FlagVerified,
				Salient: salient[block],
				Summary: fmt.Sprintf("summary of %s", block),
			}
		}
	}
	return &fakeSummaries{nodes: nodes}
}

func TestRenderShowsEverythingVerbatimWhenItFits(t *testing.T) {
	renderer := wake.New(&fakeRecords{total: 4}, summariesFor(4, nil))

	lines, err := renderer.Render(4, 208)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}

	want := []string{
		"#0 2026-07-28 memory 0",
		"#1 2026-07-28 memory 1",
		"#2 2026-07-28 memory 2",
		"#3 2026-07-28 memory 3",
	}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("lines =\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
}

func TestRenderOfNothing(t *testing.T) {
	renderer := wake.New(&fakeRecords{total: 0}, summariesFor(0, nil))

	lines, err := renderer.Render(0, 208)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if len(lines) != 0 {
		t.Fatalf("lines = %v, want none", lines)
	}
}

func TestRenderMixesSummariesAndRawMemories(t *testing.T) {
	const total = 1024
	renderer := wake.New(&fakeRecords{total: total}, summariesFor(total, nil))

	lines, err := renderer.Render(total, 40)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}

	if len(lines) > 40 {
		t.Fatalf("%d lines exceeds the budget", len(lines))
	}
	if !strings.HasPrefix(lines[0], "#0-") {
		t.Fatalf("first line = %q, want a summary of the oldest block", lines[0])
	}
	last := lines[len(lines)-1]
	if last != "#1023 2026-07-28 memory 1023" {
		t.Fatalf("last line = %q, want the newest memory verbatim", last)
	}
	for _, line := range lines {
		if !strings.HasPrefix(line, "#") {
			t.Fatalf("line %q is not a memory line", line)
		}
	}
}

func TestRenderReadsRawMemoriesInRuns(t *testing.T) {
	const total = 1024
	records := &fakeRecords{total: total}
	renderer := wake.New(records, summariesFor(total, nil))

	if _, err := renderer.Render(total, 40); err != nil {
		t.Fatalf("Render: %v", err)
	}

	if records.calls > 2 {
		t.Fatalf("read the log %d times, want one call per run of raw memories", records.calls)
	}
}

func TestRenderRefusesWhenASummaryIsMissing(t *testing.T) {
	const total = 1024
	summaries := summariesFor(total, nil)
	delete(summaries.nodes, tree.Block{Lo: 0, Hi: 512})
	renderer := wake.New(&fakeRecords{total: total}, summaries)

	_, err := renderer.Render(total, 40)

	var missing wake.MissingSummaryError
	if !errors.As(err, &missing) {
		t.Fatalf("err = %v, want MissingSummaryError", err)
	}
	if !errors.Is(err, tree.ErrNoSummary) {
		t.Fatalf("err = %v, want it to unwrap to ErrNoSummary", err)
	}
	if missing.Block.Size() < tree.MinBlock {
		t.Fatalf("missing block = %s, want a summarized block", missing.Block)
	}
}

func TestRenderKeepsSalientRegionsFiner(t *testing.T) {
	const total = 8192
	const budget = 60

	flat, err := wake.New(&fakeRecords{total: total}, summariesFor(total, nil)).Render(total, budget)
	if err != nil {
		t.Fatalf("Render flat: %v", err)
	}

	salient := map[tree.Block]bool{}
	for size := tree.MinBlock; size <= total; size *= 2 {
		block := tree.Block{Lo: 0, Hi: size}
		if block.Hi <= total {
			salient[block] = true
		}
	}
	boosted, err := wake.New(&fakeRecords{total: total}, summariesFor(total, salient)).Render(total, budget)
	if err != nil {
		t.Fatalf("Render boosted: %v", err)
	}

	if firstBlockSize(t, boosted) >= firstBlockSize(t, flat) {
		t.Fatalf("the salient oldest block did not stay finer: %q against %q", boosted[0], flat[0])
	}
	if len(boosted) > budget {
		t.Fatalf("%d lines exceeds the budget", len(boosted))
	}
}

func firstBlockSize(t *testing.T, lines []string) int {
	t.Helper()
	head, _, _ := strings.Cut(lines[0], " ")
	block, err := tree.ParseBlock(strings.TrimPrefix(head, "#"))
	if err != nil {
		t.Fatalf("first line %q is not a block: %v", lines[0], err)
	}
	return block.Size()
}
