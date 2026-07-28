package cover

import (
	"errors"

	"github.com/mateusfdl/mmemo/internal/tree"
)

const (
	SalientBoost = 8

	scale    = 1024
	maxAlpha = SalientBoost * scale
)

var ErrNoBudget = errors.New("a cover needs at least one line")

type Boost func(block tree.Block) (int, error)

func Cover(total, budget int, boost Boost) ([]tree.Block, error) {
	if total <= 0 {
		return nil, nil
	}

	if budget < 1 {
		return nil, ErrNoBudget
	}

	if total <= budget {
		return singletons(0, total), nil
	}

	cached := memoize(boost)
	low, high := int64(0), int64(maxAlpha)
	for low < high {
		mid := (low + high) / 2
		blocks, err := walk(total, mid, cached)

		if err != nil {
			return nil, err
		}

		if len(blocks) > budget {
			low = mid + 1
		} else {
			high = mid
		}
	}

	blocks, err := walk(total, low, cached)
	if err != nil {
		return nil, err
	}

	return refine(blocks, budget), nil
}

func walk(total int, alpha int64, boost Boost) ([]tree.Block, error) {
	root := 1
	for root < total {
		root *= 2
	}

	var blocks []tree.Block
	var visit func(lo, hi int) error

	visit = func(lo, hi int) error {
		if lo >= total {
			return nil
		}

		size := hi - lo
		if size > 1 {
			split, err := mustSplit(total, alpha, boost, lo, hi)
			if err != nil {
				return err
			}

			if split {
				mid := (lo + hi) / 2

				if err := visit(lo, mid); err != nil {
					return err
				}

				return visit(mid, hi)
			}
		}
		blocks = append(blocks, tree.Block{Lo: lo, Hi: hi})

		return nil
	}

	if err := visit(0, root); err != nil {
		return nil, err
	}

	return blocks, nil
}

func mustSplit(total int, alpha int64, boost Boost, lo, hi int) (bool, error) {
	size := hi - lo
	if hi > total || size < tree.MinBlock {
		return true, nil
	}

	weight, err := boost(tree.Block{Lo: lo, Hi: hi})
	if err != nil {
		return false, err
	}

	age := int64(total - lo)

	return int64(size)*int64(weight)*scale > alpha*age, nil
}

func refine(blocks []tree.Block, budget int) []tree.Block {
	for len(blocks) < budget {
		index := -1

		for i := len(blocks) - 1; i >= 0; i-- {
			if splitCost(blocks[i]) > 0 && len(blocks)+splitCost(blocks[i]) <= budget {
				index = i
				break
			}
		}

		if index < 0 {
			return blocks
		}

		block := blocks[index]
		var replacement []tree.Block
		if block.Size() == tree.MinBlock {
			replacement = singletons(block.Lo, block.Hi)
		} else {
			mid := (block.Lo + block.Hi) / 2
			replacement = []tree.Block{{Lo: block.Lo, Hi: mid}, {Lo: mid, Hi: block.Hi}}
		}

		blocks = append(blocks[:index], append(replacement, blocks[index+1:]...)...)
	}

	return blocks
}

func splitCost(block tree.Block) int {
	switch size := block.Size(); {
	case size == 1:
		return 0
	case size == tree.MinBlock:
		return tree.MinBlock - 1
	default:
		return 1
	}
}

func singletons(lo, hi int) []tree.Block {
	out := make([]tree.Block, 0, hi-lo)
	for id := lo; id < hi; id++ {
		out = append(out, tree.Block{Lo: id, Hi: id + 1})
	}
	return out
}

func memoize(boost Boost) Boost {
	seen := make(map[tree.Block]int)
	return func(block tree.Block) (int, error) {
		if weight, ok := seen[block]; ok {
			return weight, nil
		}
		weight, err := boost(block)
		if err != nil {
			return 0, err
		}
		seen[block] = weight
		return weight, nil
	}
}
