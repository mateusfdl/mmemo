package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/mateusfdl/mmemo/internal/napcheck"
	"github.com/mateusfdl/mmemo/internal/rec"
	"github.com/mateusfdl/mmemo/internal/store"
	"github.com/mateusfdl/mmemo/internal/tree"
)

type ungroundedError struct {
	numbers []string
}

func (e ungroundedError) Error() string {
	return fmt.Sprintf("%s does not appear in what you were shown: %v",
		strings.Join(e.numbers, ", "), napcheck.ErrUngrounded)
}

func (e ungroundedError) Unwrap() error {
	return napcheck.ErrUngrounded
}

func (e ungroundedError) Hint() string {
	return "Rewrite the line from the text above, or repeat with --force if the figure is a deliberate total."
}

type outOfOrderError struct {
	got  tree.Block
	next tree.Block
}

func (e outOfOrderError) Error() string {
	return fmt.Sprintf("block %s: %v", e.got, tree.ErrNapOutOfOrder)
}

func (e outOfOrderError) Unwrap() error {
	return tree.ErrNapOutOfOrder
}

func (e outOfOrderError) Hint() string {
	return fmt.Sprintf("The next one is %s. Run: mmemo nap", e.next)
}

func (c *CLI) runNap(args []string) int {
	force := false
	kept := args[:0:0]
	for _, argument := range args {
		if argument == "--force" {
			force = true
			continue
		}
		kept = append(kept, argument)
	}
	args = kept
	if len(args) != 0 && len(args) != 2 {
		return c.badUsage(`usage: mmemo nap [<lo>-<hi> "<one line>" [--force]]`)
	}

	opened, err := store.Open(c.dir)
	if err != nil {
		return c.fail(err)
	}
	levels := tree.Open(c.dir)
	total, err := opened.Count()
	if err != nil {
		return c.fail(err)
	}

	answered := false
	if len(args) == 2 {
		block, err := tree.ParseBlock(args[0])
		if err != nil {
			return c.fail(err)
		}
		status, err := c.submitNap(opened, levels, total, block, args[1], force)
		if err != nil {
			return c.fail(err)
		}
		fmt.Fprint(c.out, status)
		answered = true
	}

	prompt, err := c.nextNapPrompt(opened, levels, total)
	if err != nil {
		return c.fail(err)
	}
	if prompt == "" {
		fmt.Fprintln(c.out, "Nothing left to compress.")
		return exitOK
	}
	if answered {
		fmt.Fprintln(c.out)
	}
	fmt.Fprint(c.out, prompt)
	return exitOK
}

func (c *CLI) submitNap(opened *store.Store, levels *tree.Tree, total int, block tree.Block, summary string, force bool) (string, error) {
	status := ""
	err := opened.WithLock(func() error {
		todo, err := levels.Pending(total, 1)
		if err != nil {
			return err
		}
		if len(todo) == 0 {
			status = "Nothing left to compress.\n"
			return nil
		}
		if todo[0] != block {
			if _, err := levels.Get(block); err == nil {
				status = block.String() + " is already settled.\n"
				return nil
			}
			return outOfOrderError{got: block, next: todo[0]}
		}

		sources, err := napSources(opened, levels, block)
		if err != nil {
			return err
		}
		report := napcheck.Check(summary, sources)
		if len(report.Numbers) > 0 && !force {
			return ungroundedError{numbers: report.Numbers}
		}

		flag := byte(tree.FlagVerified)
		if !report.Grounded() {
			flag = tree.FlagWarned
		}
		salient, err := aggregateSalience(opened, levels, block)
		if err != nil {
			return err
		}
		node := tree.Node{Block: block, Flag: flag, Salient: salient, Summary: summary}
		if err := levels.Put(node); err != nil {
			return err
		}

		status = block.String() + " saved.\n"
		invented := make([]string, 0, len(report.Numbers)+len(report.Names))
		invented = append(invented, report.Numbers...)
		invented = append(invented, report.Names...)
		if len(invented) > 0 {
			status += fmt.Sprintf("Warning: %s does not appear in what you were shown. Review it later with: mmemo audit\n",
				strings.Join(invented, ", "))
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return status, nil
}

func aggregateSalience(opened *store.Store, levels *tree.Tree, block tree.Block) (bool, error) {
	if block.Size() == tree.MinBlock {
		records, err := opened.Slice(block.Lo, block.Hi)
		if err != nil {
			return false, err
		}
		for _, r := range records {
			if r.Salient {
				return true, nil
			}
		}
		return false, nil
	}

	for _, half := range halves(block) {
		node, err := levels.Get(half)
		if err != nil {
			return false, err
		}
		if node.Salient {
			return true, nil
		}
	}
	return false, nil
}

func (c *CLI) nextNapPrompt(opened *store.Store, levels *tree.Tree, total int) (string, error) {
	todo, err := levels.Pending(total, 1)
	if err != nil {
		return "", err
	}
	if len(todo) == 0 {
		return "", nil
	}
	sources, err := napSources(opened, levels, todo[0])
	if err != nil {
		return "", err
	}
	remaining, err := levels.PendingCount(total)
	if err != nil {
		return "", err
	}
	return napPrompt(todo[0], napBody(sources), remaining-1), nil
}

func napSources(opened *store.Store, levels *tree.Tree, block tree.Block) ([]string, error) {
	if block.Size() == tree.MinBlock {
		records, err := opened.Slice(block.Lo, block.Hi)
		if err != nil {
			return nil, err
		}
		lines := make([]string, 0, len(records))
		for _, record := range records {
			lines = append(lines, fmt.Sprintf("#%d %s %s", record.ID, record.Date, record.Text))
		}
		return lines, nil
	}

	lines := make([]string, 0, 2)
	for _, half := range halves(block) {
		node, err := levels.Get(half)
		if err != nil {
			return nil, fmt.Errorf("the summary of %s is needed first: %w", half, err)
		}
		lines = append(lines, fmt.Sprintf("#%s %s", half, node.Summary))
	}
	return lines, nil
}

func napBody(sources []string) string {
	var body strings.Builder
	for _, line := range sources {
		body.WriteString("  " + line + "\n")
	}
	return body.String()
}

func napPrompt(block tree.Block, body string, remaining int) string {
	var prompt strings.Builder
	fmt.Fprintf(&prompt, "Compress memories #%s into one line of at most %d bytes.\n", block, rec.TextLen)
	prompt.WriteString("Keep what has lasting effect, drop what does not. Invent nothing.\n\n")
	prompt.WriteString(body)
	prompt.WriteString("\n")
	switch {
	case remaining == 1:
		prompt.WriteString("1 compression remains after this one.\n")
	case remaining > 1:
		fmt.Fprintf(&prompt, "%d compressions remain after this one.\n", remaining)
	}
	fmt.Fprintf(&prompt, "Run: mmemo nap %s \"<your line>\"\n", block)
	return prompt.String()
}

func (c *CLI) runZoom(args []string) int {
	if len(args) != 1 {
		return c.badUsage("usage: mmemo zoom <lo>-<hi>")
	}
	block, err := tree.ParseBlock(args[0])
	if err != nil {
		return c.fail(err)
	}

	opened, err := store.Open(c.dir)
	if err != nil {
		return c.fail(err)
	}
	total, err := opened.Count()
	if err != nil {
		return c.fail(err)
	}
	if block.Lo >= total {
		return c.fail(fmt.Errorf("#%s is beyond a memory holding %s: %w",
			block, plural(total, "memory", "memories"), store.ErrMemoryNotFound))
	}

	levels := tree.Open(c.dir)
	for _, half := range halves(block) {
		if half.Lo >= total {
			continue
		}
		if err := c.printHalf(opened, levels, half, total); err != nil {
			return c.fail(err)
		}
	}
	return exitOK
}

func (c *CLI) printHalf(opened *store.Store, levels *tree.Tree, half tree.Block, total int) error {
	if half.Size() >= tree.MinBlock {
		node, err := levels.Get(half)
		if errors.Is(err, tree.ErrNoSummary) {
			fmt.Fprintf(c.out, "#%s not compressed yet\n", half)
			return nil
		}
		if err != nil {
			return err
		}
		fmt.Fprintf(c.out, "#%s %s\n", half, node.Summary)
		return nil
	}

	records, err := opened.Slice(half.Lo, min(half.Hi, total))
	if err != nil {
		return err
	}
	for _, r := range records {
		fmt.Fprintf(c.out, "#%d %s %s\n", r.ID, r.Date, r.Text)
	}
	return nil
}

func (c *CLI) runForget(args []string) int {
	if len(args) != 1 {
		return c.badUsage("usage: mmemo forget <lo>-<hi>")
	}
	block, err := tree.ParseBlock(args[0])
	if err != nil {
		return c.fail(err)
	}

	opened, err := store.Open(c.dir)
	if err != nil {
		return c.fail(err)
	}
	total, err := opened.Count()
	if err != nil {
		return c.fail(err)
	}

	levels := tree.Open(c.dir)
	var dropped []tree.Block
	err = opened.WithLock(func() error {
		var forgetErr error
		dropped, forgetErr = levels.Forget(block, total)
		return forgetErr
	})
	if err != nil {
		return c.fail(err)
	}

	fmt.Fprintf(c.out, "Forgot %s, from %s up. Run: mmemo nap\n",
		plural(len(dropped), "summary", "summaries"), dropped[0])
	return exitOK
}

func halves(block tree.Block) [2]tree.Block {
	mid := (block.Lo + block.Hi) / 2
	return [2]tree.Block{{Lo: block.Lo, Hi: mid}, {Lo: mid, Hi: block.Hi}}
}
