package cli

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/mateusfdl/mmemo/internal/index"
	"github.com/mateusfdl/mmemo/internal/rec"
	"github.com/mateusfdl/mmemo/internal/store"
	"github.com/mateusfdl/mmemo/internal/wake"
)

const (
	recallDefault = 20
	recallUsage   = "usage: mmemo recall [-n <count>] [--since <date>] [--until <date>] <terms...> | --regex <pattern>"
)

var ErrBadPattern = errors.New("not a valid regular expression")

type recallQuery struct {
	count   int
	since   string
	until   string
	pattern string
	terms   []string
}

func (c *CLI) runRecall(args []string) int {
	query := recallQuery{count: recallDefault}

	for len(args) > 0 {
		flag := args[0]
		if !strings.HasPrefix(flag, "-") {
			query.terms = append(query.terms, flag)
			args = args[1:]
			continue
		}
		if len(args) < 2 {
			return c.badUsage(recallUsage)
		}
		value := args[1]
		args = args[2:]

		switch flag {
		case "-n":
			parsed, err := strconv.Atoi(value)
			if err != nil || parsed < 1 {
				return c.badUsage("mmemo: -n wants a positive number, not " + value)
			}
			query.count = parsed
		case "--since":
			query.since = value
		case "--until":
			query.until = value
		case "--regex":
			query.pattern = value
		default:
			return c.badUsage(recallUsage)
		}
	}

	if (query.pattern == "") == (len(query.terms) == 0) {
		return c.badUsage(recallUsage)
	}

	opened, err := store.Open(c.dir)
	if err != nil {
		return c.fail(err)
	}
	lo, hi, err := opened.DateRange(query.since, query.until)
	if err != nil {
		return c.fail(err)
	}

	if query.pattern != "" {
		return c.recallByPattern(opened, query, lo, hi)
	}
	return c.recallByTerms(opened, query, lo, hi)
}

func (c *CLI) recallByPattern(opened *store.Store, query recallQuery, lo, hi int) int {
	pattern, err := regexp.Compile("(?i)" + query.pattern)
	if err != nil {
		return c.fail(fmt.Errorf("%q: %w: %v", query.pattern, ErrBadPattern, err))
	}

	matches := 0
	kept := make([]string, 0, query.count)
	err = opened.ScanRange(lo, hi, func(record rec.Record) error {
		line := wake.RecordLine(record)
		if !pattern.MatchString(line) {
			return nil
		}
		matches++
		kept = append(kept, line)
		if len(kept) > query.count {
			kept = kept[1:]
		}
		return nil
	})
	if err != nil {
		return c.fail(err)
	}

	if matches == 0 {
		fmt.Fprintln(c.out, "No match.")
		return exitOK
	}
	for _, line := range kept {
		fmt.Fprintln(c.out, line)
	}
	if len(kept) < matches {
		fmt.Fprintf(c.out, "Newest %d of %s. Narrow the search.\n", len(kept), plural(matches, "match", "matches"))
		return exitOK
	}
	fmt.Fprintf(c.out, "%s.\n", plural(matches, "match", "matches"))
	return exitOK
}

func (c *CLI) recallByTerms(opened *store.Store, query recallQuery, lo, hi int) int {
	total, err := opened.Count()
	if err != nil {
		return c.fail(err)
	}

	hits, err := index.Open(c.dir).Query(opened, total, query.terms, lo, hi, query.count)
	if err != nil {
		return c.fail(err)
	}
	if len(hits) == 0 {
		fmt.Fprintln(c.out, "No match.")
		return exitOK
	}

	for _, hit := range hits {
		record, err := opened.Get(hit.ID)
		if err != nil {
			return c.fail(err)
		}
		fmt.Fprintln(c.out, wake.RecordLine(record))
	}
	if len(hits) == query.count {
		fmt.Fprintf(c.out, "Top %d, best first. Raise -n or add terms for more.\n", len(hits))
		return exitOK
	}
	fmt.Fprintf(c.out, "%s, best first.\n", plural(len(hits), "match", "matches"))
	return exitOK
}

func (c *CLI) runReindex(args []string) int {
	if len(args) != 0 {
		return c.badUsage("usage: mmemo reindex")
	}
	opened, err := store.Open(c.dir)
	if err != nil {
		return c.fail(err)
	}

	var total int
	err = opened.WithLock(func() error {
		count, err := opened.Count()
		if err != nil {
			return err
		}
		total = count
		return index.Open(c.dir).Rebuild(opened, count)
	})
	if err != nil {
		return c.fail(err)
	}

	fmt.Fprintf(c.out, "Rebuilt the search index over %s.\n", plural(total, "memory", "memories"))
	return exitOK
}
