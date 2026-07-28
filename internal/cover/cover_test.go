package cover_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/mateusfdl/mmemo/internal/cover"
	"github.com/mateusfdl/mmemo/internal/tree"
)

func plain(tree.Block) (int, error) {
	return 1, nil
}

func salientRange(lo, hi int) cover.Boost {
	return func(block tree.Block) (int, error) {
		if block.Lo < hi && block.Hi > lo {
			return cover.SalientBoost, nil
		}
		return 1, nil
	}
}

func checkPartition(t *testing.T, blocks []tree.Block, total int) {
	t.Helper()
	next := 0
	for _, block := range blocks {
		if block.Lo != next {
			t.Fatalf("gap or overlap at %+v, expected to start at %d", block, next)
		}
		size := block.Size()
		if size != 1 && size < tree.MinBlock {
			t.Fatalf("block %s is below the summary floor", block)
		}
		if size > 1 && (size&(size-1) != 0 || block.Lo%size != 0) {
			t.Fatalf("block %s is not an aligned power of two", block)
		}
		next = block.Hi
	}
	if next != total {
		t.Fatalf("cover ends at %d, want %d", next, total)
	}
}

func TestCoverOfAnEmptyMemory(t *testing.T) {
	blocks, err := cover.Cover(0, 10, plain)
	if err != nil {
		t.Fatalf("Cover: %v", err)
	}
	if len(blocks) != 0 {
		t.Fatalf("blocks = %v, want none", blocks)
	}
}

func TestEverythingFitsVerbatim(t *testing.T) {
	blocks, err := cover.Cover(5, 208, plain)
	if err != nil {
		t.Fatalf("Cover: %v", err)
	}
	if len(blocks) != 5 {
		t.Fatalf("blocks = %v, want 5 singletons", blocks)
	}
	checkPartition(t, blocks, 5)
	for _, block := range blocks {
		if block.Size() != 1 {
			t.Fatalf("block %s is compressed although everything fits", block)
		}
	}
}

func TestCoverStaysWithinBudgetAndPartitionsTheLog(t *testing.T) {
	tests := []struct {
		total  int
		budget int
	}{
		{17, 16}, {64, 20}, {100, 30}, {1000, 40}, {5000, 151},
		{65536, 151}, {100000, 208}, {1000000, 208}, {1048576, 32},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%d memories in %d lines", tt.total, tt.budget), func(t *testing.T) {
			blocks, err := cover.Cover(tt.total, tt.budget, plain)
			if err != nil {
				t.Fatalf("Cover: %v", err)
			}
			if len(blocks) > tt.budget {
				t.Fatalf("%d blocks exceeds the budget of %d", len(blocks), tt.budget)
			}
			checkPartition(t, blocks, tt.total)
		})
	}
}

func TestDetailIsFinestAtThePresent(t *testing.T) {
	blocks, err := cover.Cover(100000, 208, plain)
	if err != nil {
		t.Fatalf("Cover: %v", err)
	}

	oldest := blocks[0]
	newest := blocks[len(blocks)-1]
	if newest.Size() >= oldest.Size() {
		t.Fatalf("newest block %s is not finer than the oldest %s", newest, oldest)
	}
	if newest.Size() != 1 {
		t.Fatalf("the newest block is %s, want a raw memory", newest)
	}
}

func TestSalienceKeepsAnOldRegionFiner(t *testing.T) {
	const total = 100000
	const budget = 208

	flat, err := cover.Cover(total, budget, plain)
	if err != nil {
		t.Fatalf("Cover flat: %v", err)
	}
	boosted, err := cover.Cover(total, budget, salientRange(1000, 1100))
	if err != nil {
		t.Fatalf("Cover boosted: %v", err)
	}

	if sizeAt(flat, 1050) <= sizeAt(boosted, 1050) {
		t.Fatalf("salient region size %d is not finer than the flat %d",
			sizeAt(boosted, 1050), sizeAt(flat, 1050))
	}
	if len(boosted) > budget {
		t.Fatalf("%d blocks exceeds the budget of %d", len(boosted), budget)
	}
	checkPartition(t, boosted, total)
}

func TestBudgetIsSpentOnThePresent(t *testing.T) {
	tight, err := cover.Cover(4096, 20, plain)
	if err != nil {
		t.Fatalf("Cover tight: %v", err)
	}
	generous, err := cover.Cover(4096, 60, plain)
	if err != nil {
		t.Fatalf("Cover generous: %v", err)
	}

	if len(generous) <= len(tight) {
		t.Fatalf("a larger budget produced %d blocks, no more than %d", len(generous), len(tight))
	}
	if sizeAt(generous, 4000) > sizeAt(tight, 4000) {
		t.Fatalf("a larger budget made the present coarser")
	}
}

func TestCoverRejectsAnImpossibleBudget(t *testing.T) {
	if _, err := cover.Cover(100, 0, plain); !errors.Is(err, cover.ErrNoBudget) {
		t.Fatalf("err = %v, want ErrNoBudget", err)
	}
}

func TestCoverSurfacesBoostFailures(t *testing.T) {
	broken := errors.New("cannot read the level")
	_, err := cover.Cover(1000, 20, func(tree.Block) (int, error) {
		return 0, broken
	})
	if !errors.Is(err, broken) {
		t.Fatalf("err = %v, want the boost failure", err)
	}
}

func sizeAt(blocks []tree.Block, id int) int {
	for _, block := range blocks {
		if id >= block.Lo && id < block.Hi {
			return block.Size()
		}
	}
	return 0
}
