package cli

import (
	"fmt"

	"github.com/mateusfdl/mmemo/internal/store"
	"github.com/mateusfdl/mmemo/internal/threads"
)

const (
	pinnedHeader = "== PINNED =="
	threadHeader = "== OPEN THREADS =="
	memoryHeader = "== MEMORY =="
)

func (c *CLI) runTrack(args []string) int {
	return c.addItem(threads.Thread, args, "usage: mmemo track \"<what you committed to>\"", "Tracking")
}

func (c *CLI) runPin(args []string) int {
	return c.addItem(threads.Pin, args, "usage: mmemo pin \"<a fact that must never fade>\"", "Pinned")
}

func (c *CLI) addItem(kind threads.Kind, args []string, usage, verb string) int {
	if len(args) != 1 {
		return c.badUsage(usage)
	}
	opened, err := store.Open(c.dir)
	if err != nil {
		return c.fail(err)
	}

	var item threads.Item
	err = opened.WithLock(func() error {
		var addErr error
		item, addErr = threads.Open(c.dir).Add(kind, c.clock.Today(), args[0])
		return addErr
	})
	if err != nil {
		return c.fail(err)
	}

	fmt.Fprintf(c.out, "%s %s: %s\n", verb, item.Reference(), item.Text)
	return exitOK
}

func (c *CLI) runClose(args []string) int {
	return c.removeItem(threads.Thread, args, "usage: mmemo close <T0000>", "Closed")
}

func (c *CLI) runUnpin(args []string) int {
	return c.removeItem(threads.Pin, args, "usage: mmemo unpin <P0000>", "Unpinned")
}

func (c *CLI) removeItem(kind threads.Kind, args []string, usage, verb string) int {
	if len(args) != 1 {
		return c.badUsage(usage)
	}
	reference, id, err := threads.ParseReference(args[0])
	if err != nil {
		return c.fail(err)
	}
	if reference != kind {
		return c.fail(fmt.Errorf("%s is a %s reference: %w", args[0], kindName(reference), threads.ErrNotFound))
	}

	opened, err := store.Open(c.dir)
	if err != nil {
		return c.fail(err)
	}

	var item threads.Item
	err = opened.WithLock(func() error {
		var removeErr error
		item, removeErr = threads.Open(c.dir).Remove(kind, id, c.clock.Today())
		return removeErr
	})
	if err != nil {
		return c.fail(err)
	}

	fmt.Fprintf(c.out, "%s %s: %s\n", verb, item.Reference(), item.Text)
	if kind == threads.Thread {
		fmt.Fprintln(c.out, `Record what came of it: mmemo note "<the outcome>"`)
	}
	return exitOK
}

func kindName(kind threads.Kind) string {
	switch kind {
	case threads.Thread:
		return "thread"
	case threads.Pin:
		return "pin"
	default:
		return "unknown"
	}
}

func sections(state threads.State) []string {
	var lines []string
	if len(state.Pins) > 0 {
		lines = append(lines, pinnedHeader)
		for _, item := range state.Pins {
			lines = append(lines, item.Line())
		}
	}
	if len(state.Threads) > 0 {
		lines = append(lines, threadHeader)
		for _, item := range state.Threads {
			lines = append(lines, item.Line())
		}
	}
	if len(lines) > 0 {
		lines = append(lines, memoryHeader)
	}
	return lines
}
