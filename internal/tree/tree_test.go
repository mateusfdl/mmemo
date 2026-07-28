package tree_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mateusfdl/mmemo/internal/rec"
	"github.com/mateusfdl/mmemo/internal/tree"
)

func opened(t *testing.T) (*tree.Tree, string) {
	t.Helper()
	dir := t.TempDir()
	return tree.Open(dir), dir
}

func put(t *testing.T, tr *tree.Tree, lo, hi int, summary string) {
	t.Helper()
	node := tree.Node{Block: tree.Block{Lo: lo, Hi: hi}, Flag: tree.FlagVerified, Summary: summary}
	if err := tr.Put(node); err != nil {
		t.Fatalf("Put %d-%d: %v", lo, hi-1, err)
	}
}

func fillLevel(t *testing.T, tr *tree.Tree, size, count int) {
	t.Helper()
	for k := range count {
		put(t, tr, k*size, (k+1)*size, fmt.Sprintf("summary of %d-%d", k*size, (k+1)*size-1))
	}
}

func TestBlockString(t *testing.T) {
	got := tree.Block{Lo: 16, Hi: 32}.String()
	if got != "16-31" {
		t.Fatalf("String = %q, want %q", got, "16-31")
	}
}

func TestParseBlock(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want tree.Block
		err  error
	}{
		{"smallest", "0-15", tree.Block{Lo: 0, Hi: 16}, nil},
		{"aligned second", "16-31", tree.Block{Lo: 16, Hi: 32}, nil},
		{"larger", "0-63", tree.Block{Lo: 0, Hi: 64}, nil},
		{"pair below the summary floor", "0-1", tree.Block{Lo: 0, Hi: 2}, nil},
		{"unaligned", "8-23", tree.Block{}, tree.ErrBadBlock},
		{"not a power of two", "0-2", tree.Block{}, tree.ErrBadBlock},
		{"single memory", "3-3", tree.Block{}, tree.ErrBadBlock},
		{"reversed", "31-16", tree.Block{}, tree.ErrBadBlock},
		{"negative", "-4-8", tree.Block{}, tree.ErrBadBlock},
		{"missing dash", "1631", tree.Block{}, tree.ErrBadBlock},
		{"not a number", "a-b", tree.Block{}, tree.ErrBadBlock},
		{"empty", "", tree.Block{}, tree.ErrBadBlock},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tree.ParseBlock(tt.in)
			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			if got != tt.want {
				t.Fatalf("block = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestPutAndGetRoundTrip(t *testing.T) {
	tr, _ := opened(t)

	node := tree.Node{
		Block:   tree.Block{Lo: 0, Hi: 16},
		Flag:    tree.FlagWarned,
		Salient: true,
		Summary: "the first sixteen memories, compressed",
	}
	if err := tr.Put(node); err != nil {
		t.Fatalf("Put: %v", err)
	}

	got, err := tr.Get(tree.Block{Lo: 0, Hi: 16})
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != node {
		t.Fatalf("node = %+v, want %+v", got, node)
	}
}

func TestPutWritesFixedWidthRecords(t *testing.T) {
	tr, dir := opened(t)
	fillLevel(t, tr, 16, 2)

	raw, err := os.ReadFile(filepath.Join(dir, "TREE", "16"))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if len(raw) != 2*tree.RecLen {
		t.Fatalf("level size = %d, want %d", len(raw), 2*tree.RecLen)
	}
	first := ". 0 summary of 0-15"
	want := first + strings.Repeat(" ", tree.RecLen-1-len(first)) + "\n"
	if string(raw[:tree.RecLen]) != want {
		t.Fatalf("first record = %q, want %q", string(raw[:tree.RecLen]), want)
	}
}

func TestGetMissingSummary(t *testing.T) {
	tr, _ := opened(t)

	if _, err := tr.Get(tree.Block{Lo: 0, Hi: 16}); !errors.Is(err, tree.ErrNoSummary) {
		t.Fatalf("err on empty level = %v, want ErrNoSummary", err)
	}

	fillLevel(t, tr, 16, 1)
	if _, err := tr.Get(tree.Block{Lo: 16, Hi: 32}); !errors.Is(err, tree.ErrNoSummary) {
		t.Fatalf("err past the level = %v, want ErrNoSummary", err)
	}
}

func TestPutRejectsOutOfOrderBlocks(t *testing.T) {
	tr, _ := opened(t)

	node := tree.Node{Block: tree.Block{Lo: 16, Hi: 32}, Flag: tree.FlagVerified, Summary: "too early"}
	if err := tr.Put(node); !errors.Is(err, tree.ErrNapOutOfOrder) {
		t.Fatalf("err = %v, want ErrNapOutOfOrder", err)
	}

	fillLevel(t, tr, 16, 1)
	repeat := tree.Node{Block: tree.Block{Lo: 0, Hi: 16}, Flag: tree.FlagVerified, Summary: "again"}
	if err := tr.Put(repeat); !errors.Is(err, tree.ErrNapOutOfOrder) {
		t.Fatalf("repeat err = %v, want ErrNapOutOfOrder", err)
	}
}

func TestPutRejectsInvalidNodes(t *testing.T) {
	tr, _ := opened(t)

	tests := []struct {
		name string
		node tree.Node
		want error
	}{
		{
			"block below the summary floor",
			tree.Node{Block: tree.Block{Lo: 0, Hi: 8}, Flag: tree.FlagVerified, Summary: "too small"},
			tree.ErrBadBlock,
		},
		{
			"unknown flag",
			tree.Node{Block: tree.Block{Lo: 0, Hi: 16}, Flag: 'x', Summary: "bad flag"},
			tree.ErrBadFlag,
		},
		{
			"empty summary",
			tree.Node{Block: tree.Block{Lo: 0, Hi: 16}, Flag: tree.FlagVerified, Summary: "  "},
			rec.ErrTextEmpty,
		},
		{
			"summary too long",
			tree.Node{Block: tree.Block{Lo: 0, Hi: 16}, Flag: tree.FlagVerified, Summary: strings.Repeat("x", 281)},
			rec.ErrTextTooLong,
		},
		{
			"multiline summary",
			tree.Node{Block: tree.Block{Lo: 0, Hi: 16}, Flag: tree.FlagVerified, Summary: "a\nb"},
			rec.ErrTextMultiline,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tr.Put(tt.node); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestPending(t *testing.T) {
	tests := []struct {
		name   string
		total  int
		built  map[int]int
		want   []string
		atMost int
	}{
		{"nothing to compress yet", 15, nil, nil, 0},
		{"one block due", 16, nil, []string{"0-15"}, 0},
		{"still one block due", 31, nil, []string{"0-15"}, 0},
		{"two blocks and their parent", 32, nil, []string{"0-15", "16-31", "0-31"}, 0},
		{"parent due once the leaves exist", 32, map[int]int{16: 2}, []string{"0-31"}, 0},
		{"nothing left", 32, map[int]int{16: 2, 32: 1}, nil, 0},
		{"whole tree from scratch", 64, nil, []string{"0-15", "16-31", "32-47", "48-63", "0-31", "32-63", "0-63"}, 0},
		{"leaves done, parents and root left", 64, map[int]int{16: 4}, []string{"0-31", "32-63", "0-63"}, 0},
		{"then the root", 64, map[int]int{16: 4, 32: 2}, []string{"0-63"}, 0},
		{"limit stops early", 64, nil, []string{"0-15", "16-31"}, 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr, _ := opened(t)
			for size, count := range tt.built {
				fillLevel(t, tr, size, count)
			}

			got, err := tr.Pending(tt.total, tt.atMost)
			if err != nil {
				t.Fatalf("Pending: %v", err)
			}
			names := make([]string, 0, len(got))
			for _, block := range got {
				names = append(names, block.String())
			}
			if strings.Join(names, ",") != strings.Join(tt.want, ",") {
				t.Fatalf("pending = %v, want %v", names, tt.want)
			}

			if tt.atMost == 0 {
				count, err := tr.PendingCount(tt.total)
				if err != nil {
					t.Fatalf("PendingCount: %v", err)
				}
				if count != len(tt.want) {
					t.Fatalf("PendingCount = %d, want %d", count, len(tt.want))
				}
			}
		})
	}
}

func TestPendingIgnoresLevelsBuiltBeyondTheSnapshot(t *testing.T) {
	tr, _ := opened(t)
	fillLevel(t, tr, 16, 4)

	count, err := tr.PendingCount(32)
	if err != nil {
		t.Fatalf("PendingCount: %v", err)
	}
	if count != 1 {
		t.Fatalf("PendingCount = %d, want 1", count)
	}
}

func TestForgetDropsTheBlockAndEverythingBuiltOnIt(t *testing.T) {
	tr, dir := opened(t)
	fillLevel(t, tr, 16, 4)
	fillLevel(t, tr, 32, 2)
	fillLevel(t, tr, 64, 1)

	dropped, err := tr.Forget(tree.Block{Lo: 16, Hi: 32}, 64)
	if err != nil {
		t.Fatalf("Forget: %v", err)
	}

	names := make([]string, 0, len(dropped))
	for _, block := range dropped {
		names = append(names, block.String())
	}
	want := []string{"16-31", "32-47", "48-63", "0-31", "32-63", "0-63"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("dropped = %v, want %v", names, want)
	}

	sizes := map[string]int{"16": 1 * tree.RecLen, "32": 0, "64": 0}
	for name, wantSize := range sizes {
		info, err := os.Stat(filepath.Join(dir, "TREE", name))
		if err != nil {
			t.Fatalf("Stat %s: %v", name, err)
		}
		if int(info.Size()) != wantSize {
			t.Fatalf("level %s size = %d, want %d", name, info.Size(), wantSize)
		}
	}
}

func TestForgetOnAMissingSummary(t *testing.T) {
	tr, _ := opened(t)
	fillLevel(t, tr, 16, 1)

	if _, err := tr.Forget(tree.Block{Lo: 16, Hi: 32}, 32); !errors.Is(err, tree.ErrNoSummary) {
		t.Fatalf("err = %v, want ErrNoSummary", err)
	}
}

func TestForgetThenPendingRebuilds(t *testing.T) {
	tr, _ := opened(t)
	fillLevel(t, tr, 16, 2)
	fillLevel(t, tr, 32, 1)

	if _, err := tr.Forget(tree.Block{Lo: 0, Hi: 16}, 32); err != nil {
		t.Fatalf("Forget: %v", err)
	}

	pending, err := tr.Pending(32, 0)
	if err != nil {
		t.Fatalf("Pending: %v", err)
	}
	names := make([]string, 0, len(pending))
	for _, block := range pending {
		names = append(names, block.String())
	}
	want := []string{"0-15", "16-31", "0-31"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("pending = %v, want %v", names, want)
	}
}

func TestTornTailIsRepairedBeforeTheNextPut(t *testing.T) {
	tr, dir := opened(t)
	fillLevel(t, tr, 16, 1)

	path := filepath.Join(dir, "TREE", "16")
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	if _, err := file.Write([]byte("torn")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	put(t, tr, 16, 32, "the second block")

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if info.Size() != 2*tree.RecLen {
		t.Fatalf("level size = %d, want %d", info.Size(), 2*tree.RecLen)
	}
}

func TestGetRejectsACorruptRecord(t *testing.T) {
	tr, dir := opened(t)
	fillLevel(t, tr, 16, 1)

	file, err := os.OpenFile(filepath.Join(dir, "TREE", "16"), os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	if _, err := file.WriteAt([]byte("?"), 0); err != nil {
		t.Fatalf("WriteAt: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if _, err := tr.Get(tree.Block{Lo: 0, Hi: 16}); !errors.Is(err, tree.ErrCorruptSummary) {
		t.Fatalf("err = %v, want ErrCorruptSummary", err)
	}
}

func TestSetFlagUpgradesASummaryInPlace(t *testing.T) {
	tr, _ := opened(t)
	node := tree.Node{Block: tree.Block{Lo: 0, Hi: 16}, Flag: tree.FlagWarned, Summary: "a doubtful summary"}
	if err := tr.Put(node); err != nil {
		t.Fatalf("Put: %v", err)
	}

	if err := tr.SetFlag(node.Block, tree.FlagConfirmed); err != nil {
		t.Fatalf("SetFlag: %v", err)
	}

	got, err := tr.Get(node.Block)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	want := tree.Node{Block: node.Block, Flag: tree.FlagConfirmed, Summary: "a doubtful summary"}
	if got != want {
		t.Fatalf("node = %+v, want %+v", got, want)
	}
}

func TestSetFlagRejectsBadInput(t *testing.T) {
	tr, _ := opened(t)
	fillLevel(t, tr, 16, 1)

	if err := tr.SetFlag(tree.Block{Lo: 0, Hi: 16}, 'x'); !errors.Is(err, tree.ErrBadFlag) {
		t.Fatalf("err = %v, want ErrBadFlag", err)
	}
	if err := tr.SetFlag(tree.Block{Lo: 16, Hi: 32}, tree.FlagConfirmed); !errors.Is(err, tree.ErrNoSummary) {
		t.Fatalf("err = %v, want ErrNoSummary", err)
	}
}

func TestWalkVisitsEveryNodeFromTheFinestLevelUp(t *testing.T) {
	tr, _ := opened(t)
	fillLevel(t, tr, 16, 4)
	fillLevel(t, tr, 32, 2)
	fillLevel(t, tr, 64, 1)

	var seen []string
	if err := tr.Walk(func(node tree.Node) error {
		seen = append(seen, node.Block.String())
		return nil
	}); err != nil {
		t.Fatalf("Walk: %v", err)
	}

	want := "0-15,16-31,32-47,48-63,0-31,32-63,0-63"
	if strings.Join(seen, ",") != want {
		t.Fatalf("walked %v, want %v", seen, want)
	}
}

func TestWalkOfAnEmptyTree(t *testing.T) {
	tr, _ := opened(t)

	count := 0
	if err := tr.Walk(func(tree.Node) error {
		count++
		return nil
	}); err != nil {
		t.Fatalf("Walk: %v", err)
	}
	if count != 0 {
		t.Fatalf("walked %d nodes, want none", count)
	}
}
