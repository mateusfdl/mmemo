package cli

import (
	"fmt"
	"sort"
	"strconv"

	"github.com/mateusfdl/mmemo/internal/store"
	"github.com/mateusfdl/mmemo/internal/tree"
)

const (
	auditDefault = 3
	auditUsage   = "usage: mmemo audit [-n <count>] | mmemo audit ok <lo>-<hi>"
)

type flagCounts struct {
	unreviewed int
	warned     int
	confirmed  int
}

func (f flagCounts) total() int {
	return f.unreviewed + f.warned + f.confirmed
}

func (c *CLI) runAudit(args []string) int {
	if len(args) == 2 && args[0] == "ok" {
		return c.confirmSummary(args[1])
	}

	want := auditDefault
	for len(args) > 0 {
		if args[0] != "-n" || len(args) < 2 {
			return c.badUsage(auditUsage)
		}
		parsed, err := strconv.Atoi(args[1])
		if err != nil || parsed < 1 {
			return c.badUsage("mmemo: -n wants a positive number, not " + args[1])
		}
		want = parsed
		args = args[2:]
	}

	opened, err := store.Open(c.dir)
	if err != nil {
		return c.fail(err)
	}
	levels := tree.Open(c.dir)

	candidates, err := auditCandidates(levels)
	if err != nil {
		return c.fail(err)
	}
	if len(candidates) == 0 {
		fmt.Fprintln(c.out, "Every summary has been reviewed.")
		return exitOK
	}
	if len(candidates) > want {
		candidates = candidates[:want]
	}

	fmt.Fprintf(c.out, "Check %s against the memories they were built from.\n",
		plural(len(candidates), "summary", "summaries"))
	for _, node := range candidates {
		sources, err := napSources(opened, levels, node.Block)
		if err != nil {
			return c.fail(err)
		}
		fmt.Fprintf(c.out, "\n#%s %s\n", node.Block, node.Summary)
		if node.Flag == tree.FlagWarned {
			fmt.Fprintln(c.out, "This one was saved with a warning.")
		}
		fmt.Fprintln(c.out, "built from:")
		fmt.Fprint(c.out, napBody(sources))
		fmt.Fprintf(c.out, "Keep it: mmemo audit ok %s\nRewrite it: mmemo forget %s\n", node.Block, node.Block)
	}
	return exitOK
}

func auditCandidates(levels *tree.Tree) ([]tree.Node, error) {
	var candidates []tree.Node
	err := levels.Walk(func(node tree.Node) error {
		if node.Flag != tree.FlagConfirmed {
			candidates = append(candidates, node)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.SliceStable(candidates, func(a, b int) bool {
		left, right := candidates[a], candidates[b]
		if (left.Flag == tree.FlagWarned) != (right.Flag == tree.FlagWarned) {
			return left.Flag == tree.FlagWarned
		}
		if left.Block.Size() != right.Block.Size() {
			return left.Block.Size() > right.Block.Size()
		}
		return left.Block.Lo < right.Block.Lo
	})
	return candidates, nil
}

func (c *CLI) confirmSummary(reference string) int {
	block, err := tree.ParseBlock(reference)
	if err != nil {
		return c.fail(err)
	}
	opened, err := store.Open(c.dir)
	if err != nil {
		return c.fail(err)
	}

	levels := tree.Open(c.dir)
	err = opened.WithLock(func() error {
		return levels.SetFlag(block, tree.FlagConfirmed)
	})
	if err != nil {
		return c.fail(err)
	}

	fmt.Fprintf(c.out, "%s confirmed.\n", block)
	return exitOK
}

func summaryFlags(levels *tree.Tree) (flagCounts, error) {
	counts := flagCounts{}
	err := levels.Walk(func(node tree.Node) error {
		switch node.Flag {
		case tree.FlagWarned:
			counts.warned++
		case tree.FlagConfirmed:
			counts.confirmed++
		case tree.FlagVerified:
			counts.unreviewed++
		default:
			return fmt.Errorf("summary %s has flag %q: %w", node.Block, node.Flag, tree.ErrBadFlag)
		}
		return nil
	})
	if err != nil {
		return flagCounts{}, err
	}
	return counts, nil
}
