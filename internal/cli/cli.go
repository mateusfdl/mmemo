package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mateusfdl/mmemo/internal/clock"
	"github.com/mateusfdl/mmemo/internal/index"
	"github.com/mateusfdl/mmemo/internal/rec"
	"github.com/mateusfdl/mmemo/internal/store"
	"github.com/mateusfdl/mmemo/internal/threads"
	"github.com/mateusfdl/mmemo/internal/tree"
)

const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2

	DirEnv = "MMEMO_DIR"
)

type CLI struct {
	dir   string
	clock clock.Clock
	out   io.Writer
	err   io.Writer
}

func New(dir string, now clock.Clock, out, errOut io.Writer) *CLI {
	return &CLI{dir: dir, clock: now, out: out, err: errOut}
}

func MemoryDir() (string, error) {
	if dir := os.Getenv(DirEnv); dir != "" {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locating the home directory: %w", err)
	}
	return filepath.Join(home, ".mmemo", "memory"), nil
}

func (c *CLI) Run(args []string) int {
	if len(args) == 0 {
		return c.usage()
	}
	switch args[0] {
	case "init":
		return c.runInit(args[1:])
	case "prompt":
		return c.runPrompt(args[1:])
	case "wake":
		return c.runWake(args[1:])
	case "note":
		return c.runNote(args[1:])
	case "nap":
		return c.runNap(args[1:])
	case "audit":
		return c.runAudit(args[1:])
	case "track":
		return c.runTrack(args[1:])
	case "close":
		return c.runClose(args[1:])
	case "pin":
		return c.runPin(args[1:])
	case "unpin":
		return c.runUnpin(args[1:])
	case "reindex":
		return c.runReindex(args[1:])
	case "recall":
		return c.runRecall(args[1:])
	case "zoom":
		return c.runZoom(args[1:])
	case "forget":
		return c.runForget(args[1:])
	case "verify":
		return c.runVerify(args[1:])
	case "stats":
		return c.runStats(args[1:])
	default:
		return c.usage()
	}
}

func (c *CLI) runInit(args []string) int {
	if len(args) != 0 {
		return c.usage()
	}
	_, openErr := store.Open(c.dir)
	fresh := errors.Is(openErr, store.ErrNotInitialized)
	if openErr != nil && !fresh {
		return c.fail(openErr)
	}

	opened, err := store.Create(c.dir)
	if err != nil {
		return c.fail(err)
	}
	if fresh {
		fmt.Fprintf(c.out, "Created %s: this machine's memory, one identity, forever.\n", c.dir)
	} else {
		count, err := opened.Count()
		if err != nil {
			return c.fail(err)
		}
		fmt.Fprintf(c.out, "Found %s: %s.\n", c.dir, plural(count, "memory", "memories"))
	}
	fmt.Fprint(c.out, "\nPaste this at the top of your agent instructions (AGENTS.md or CLAUDE.md):\n\n")
	fmt.Fprint(c.out, PromptBlock)
	return exitOK
}

func (c *CLI) runPrompt(args []string) int {
	block := PromptBlock
	for len(args) > 0 {
		if args[0] != "--awake" {
			return c.badUsage("usage: mmemo prompt [--awake]")
		}
		block = AwakePromptBlock
		args = args[1:]
	}
	fmt.Fprint(c.out, block)
	return exitOK
}

func (c *CLI) runNote(args []string) int {
	salient := false
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		switch args[0] {
		case "-s":
			salient = true
			args = args[1:]
		default:
			return c.badUsage("mmemo: unknown flag for note: " + args[0])
		}
	}
	if len(args) != 1 {
		return c.badUsage(`usage: mmemo note [-s] "<one line, at most 280 bytes>"`)
	}

	opened, err := store.Open(c.dir)
	if err != nil {
		return c.fail(err)
	}

	var saved rec.Record
	err = opened.WithLock(func() error {
		written, appendErr := opened.AppendLocked(c.clock.Today(), salient, args[0])
		if appendErr != nil {
			return appendErr
		}
		saved = written
		_, buildErr := index.Open(c.dir).BuildDue(opened, written.ID+1)
		return buildErr
	})
	if err != nil {
		return c.fail(err)
	}

	mark := "."
	if saved.Salient {
		mark = " (salient)."
	}
	fmt.Fprintf(c.out, "Saved as #%d on %s%s\n", saved.ID, saved.Date, mark)

	prompt, err := c.nextNapPrompt(opened, tree.Open(c.dir), saved.ID+1)
	if err != nil {
		return c.fail(err)
	}
	if prompt != "" {
		fmt.Fprintf(c.out, "\n%s", prompt)
	}
	return exitOK
}

func (c *CLI) runVerify(args []string) int {
	from := 0
	for len(args) > 0 {
		switch args[0] {
		case "--from":
			if len(args) < 2 {
				return c.badUsage("usage: mmemo verify [--from <id>]")
			}
			parsed, err := strconv.Atoi(args[1])
			if err != nil || parsed < 0 {
				return c.badUsage("mmemo: --from wants a memory id, not " + args[1])
			}
			from = parsed
			args = args[2:]
		default:
			return c.badUsage("usage: mmemo verify [--from <id>]")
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
	if err := opened.VerifyChain(from); err != nil {
		return c.fail(err)
	}
	fmt.Fprintf(c.out, "Verified %s from #%d. The chain is intact.\n",
		plural(count-from, "memory", "memories"), from)
	return exitOK
}

func (c *CLI) runStats(args []string) int {
	if len(args) != 0 {
		return c.badUsage("usage: mmemo stats")
	}
	opened, err := store.Open(c.dir)
	if err != nil {
		return c.fail(err)
	}
	count, err := opened.Count()
	if err != nil {
		return c.fail(err)
	}

	fmt.Fprintf(c.out, "memories: %d\n", count)
	if count > 0 {
		newest, err := opened.Get(count - 1)
		if err != nil {
			return c.fail(err)
		}
		fmt.Fprintf(c.out, "newest:   #%d on %s\n", newest.ID, newest.Date)

		covered, err := index.Open(c.dir).Covered()
		if err != nil {
			return c.fail(err)
		}
		fmt.Fprintf(c.out, "indexed:  %d of %d\n", min(covered, count), count)
	}

	flags, err := summaryFlags(tree.Open(c.dir))
	if err != nil {
		return c.fail(err)
	}
	fmt.Fprintf(c.out, "summaries: %d (%d unreviewed, %d warned, %d confirmed)\n",
		flags.total(), flags.unreviewed, flags.warned, flags.confirmed)

	state, err := threads.Open(c.dir).Load()
	if err != nil {
		return c.fail(err)
	}
	fmt.Fprintf(c.out, "threads:  %d open\n", len(state.Threads))
	fmt.Fprintf(c.out, "pins:     %d\n", len(state.Pins))
	return exitOK
}

type hinter interface {
	Hint() string
}

func (c *CLI) fail(err error) int {
	fmt.Fprintf(c.err, "mmemo: %v\n", err)
	if errors.Is(err, store.ErrNotInitialized) {
		fmt.Fprintln(c.err, "To create one, run: mmemo init")
	}
	var hint hinter
	if errors.As(err, &hint) {
		fmt.Fprintln(c.err, hint.Hint())
	}
	return exitError
}

func (c *CLI) badUsage(message string) int {
	fmt.Fprintln(c.err, message)
	return exitUsage
}

func (c *CLI) usage() int {
	fmt.Fprint(c.err, usageText)
	return exitUsage
}

func plural(count int, one, many string) string {
	if count == 1 {
		return fmt.Sprintf("%d %s", count, one)
	}
	return fmt.Sprintf("%d %s", count, many)
}
