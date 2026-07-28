package wake

import (
	"errors"
	"fmt"

	"github.com/mateusfdl/mmemo/internal/cover"
	"github.com/mateusfdl/mmemo/internal/rec"
	"github.com/mateusfdl/mmemo/internal/tree"
)

const Budget = 208

type Records interface {
	Slice(lo, hi int) ([]rec.Record, error)
}

type Summaries interface {
	Get(block tree.Block) (tree.Node, error)
}

type MissingSummaryError struct {
	Block tree.Block
}

func (e MissingSummaryError) Error() string {
	return fmt.Sprintf("the memory context needs #%s: %v", e.Block, tree.ErrNoSummary)
}

func (e MissingSummaryError) Unwrap() error {
	return tree.ErrNoSummary
}

type Renderer struct {
	records   Records
	summaries Summaries
}

func New(records Records, summaries Summaries) *Renderer {
	return &Renderer{records: records, summaries: summaries}
}

func (r *Renderer) Render(total, budget int) ([]string, error) {
	blocks, err := cover.Cover(total, budget, r.boost)
	if err != nil {
		return nil, err
	}

	lines := make([]string, 0, len(blocks))
	for i := 0; i < len(blocks); {
		if blocks[i].Size() > 1 {
			line, err := r.summaryLine(blocks[i])
			if err != nil {
				return nil, err
			}
			lines = append(lines, line)
			i++
			continue
		}

		run := i
		for run < len(blocks) && blocks[run].Size() == 1 {
			run++
		}
		records, err := r.records.Slice(blocks[i].Lo, blocks[run-1].Hi)
		if err != nil {
			return nil, err
		}
		for _, record := range records {
			lines = append(lines, RecordLine(record))
		}
		i = run
	}
	return lines, nil
}

func RecordLine(record rec.Record) string {
	return fmt.Sprintf("#%d %s %s", record.ID, record.Date, record.Text)
}

func (r *Renderer) summaryLine(block tree.Block) (string, error) {
	node, err := r.summaries.Get(block)
	if errors.Is(err, tree.ErrNoSummary) {
		return "", MissingSummaryError{Block: block}
	}
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("#%s %s", block, node.Summary), nil
}

func (r *Renderer) boost(block tree.Block) (int, error) {
	node, err := r.summaries.Get(block)
	if errors.Is(err, tree.ErrNoSummary) {
		return 1, nil
	}
	if err != nil {
		return 0, err
	}
	if node.Salient {
		return cover.SalientBoost, nil
	}
	return 1, nil
}
