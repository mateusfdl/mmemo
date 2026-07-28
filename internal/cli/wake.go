package cli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/mateusfdl/mmemo/internal/page"
	"github.com/mateusfdl/mmemo/internal/store"
	"github.com/mateusfdl/mmemo/internal/threads"
	"github.com/mateusfdl/mmemo/internal/tree"
	"github.com/mateusfdl/mmemo/internal/wake"
)

const (
	partBytes = 18000
	partLines = 400

	wakeUsage = "usage: mmemo wake [--lines <n>] [<part>@<total>]"
)

func (c *CLI) runWake(args []string) int {
	budget := wake.Budget
	part := 1
	snapshot := -1

	for len(args) > 0 {
		switch {
		case args[0] == "--lines":
			if len(args) < 2 {
				return c.badUsage(wakeUsage)
			}
			parsed, err := strconv.Atoi(args[1])
			if err != nil || parsed < 1 {
				return c.badUsage("mmemo: --lines wants a positive number, not " + args[1])
			}
			budget = parsed
			args = args[2:]
		case strings.HasPrefix(args[0], "-"):
			return c.badUsage(wakeUsage)
		default:
			parsedPart, parsedSnapshot, err := parseResume(args[0])
			if err != nil {
				return c.badUsage(wakeUsage)
			}
			part, snapshot = parsedPart, parsedSnapshot
			args = args[1:]
		}
	}

	opened, err := store.Open(c.dir)
	if err != nil {
		return c.fail(err)
	}
	count, err := opened.Count()
	if err != nil {
		return c.fail(err)
	}
	total := count
	if snapshot >= 0 {
		if snapshot > count {
			return c.fail(fmt.Errorf("snapshot %d, but the log holds %s: %w",
				snapshot, plural(count, "memory", "memories"), store.ErrMemoryNotFound))
		}
		total = snapshot
	}

	levels := tree.Open(c.dir)
	state, err := threads.Open(c.dir).Load()
	if err != nil {
		return c.fail(err)
	}

	lines := sections(state)
	memoryBudget := max(1, budget-len(lines))
	if total == 0 {
		lines = append(lines, `No memories yet. Record the first with: mmemo note "<one line>"`)
	} else {
		memory, err := wake.New(opened, levels).Render(total, memoryBudget)
		var missing wake.MissingSummaryError
		if errors.As(err, &missing) {
			return c.refuseWake(opened, levels, total, missing)
		}
		if err != nil {
			return c.fail(err)
		}
		lines = append(lines, memory...)
	}

	parts, err := page.Split(lines, partBytes, partLines)
	if err != nil {
		return c.fail(err)
	}
	if part < 1 || part > len(parts) {
		return c.fail(fmt.Errorf("no part %d: the memory has %s: %w",
			part, plural(len(parts), "part", "parts"), store.ErrMemoryNotFound))
	}

	if len(parts) > 1 {
		fmt.Fprintf(c.out, "Your memory, part %d of %d, oldest first (%s).\n",
			part, len(parts), plural(total, "memory", "memories"))
	}
	for _, line := range parts[part-1] {
		fmt.Fprintln(c.out, line)
	}
	if part < len(parts) {
		fmt.Fprintf(c.out, "Not awake yet. Run: mmemo wake %d@%d\n", part+1, total)
		return exitOK
	}

	fmt.Fprintln(c.out, "You are awake.")
	prompt, err := c.nextNapPrompt(opened, levels, total)
	if err != nil {
		return c.fail(err)
	}
	if prompt != "" {
		fmt.Fprintf(c.out, "\n%s", prompt)
	}
	return exitOK
}

func (c *CLI) refuseWake(opened *store.Store, levels *tree.Tree, total int, missing wake.MissingSummaryError) int {
	pending, err := levels.PendingCount(total)
	if err != nil {
		return c.fail(err)
	}
	prompt, err := c.nextNapPrompt(opened, levels, total)
	if err != nil {
		return c.fail(err)
	}

	fmt.Fprintf(c.out, "Cannot wake: the memory context needs #%s, which is not compressed yet.\n", missing.Block)
	fmt.Fprintf(c.out, "Do the %s below, then run mmemo wake again.\n\n",
		plural(pending, "compression", "compressions"))
	fmt.Fprint(c.out, prompt)
	return exitError
}

func parseResume(text string) (int, int, error) {
	partText, snapshotText, found := strings.Cut(text, "@")
	if !found {
		return 0, 0, fmt.Errorf("%q is not <part>@<total>", text)
	}
	part, partErr := strconv.Atoi(partText)
	snapshot, snapshotErr := strconv.Atoi(snapshotText)
	if partErr != nil || snapshotErr != nil || part < 1 || snapshot < 0 {
		return 0, 0, fmt.Errorf("%q is not <part>@<total>", text)
	}
	return part, snapshot, nil
}
