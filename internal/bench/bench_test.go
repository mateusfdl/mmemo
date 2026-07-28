package bench

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/mateusfdl/mmemo/internal/index"
	"github.com/mateusfdl/mmemo/internal/rec"
	"github.com/mateusfdl/mmemo/internal/store"
	"github.com/mateusfdl/mmemo/internal/tree"
	"github.com/mateusfdl/mmemo/internal/wake"
)

const (
	corpusSize = 1000000
	budget     = 208
)

var snapshots = []int{10000, 100000, corpusSize}

var (
	subjects = []string{"deploy", "kernel", "invoice", "meeting", "backup", "migration", "rollout", "incident"}
	verbs    = []string{"failed", "succeeded", "was queued", "was retried", "was rolled back"}
	projects = []string{"gentis", "farmers-core-service", "runsmith", "domainlurker", "traive"}
	rareWord = "pangolin"
)

func memoryText(id int) string {
	text := fmt.Sprintf("%s %s for %s on run %d with tenant beta and a note about the log",
		subjects[id%len(subjects)], verbs[id%len(verbs)], projects[id%len(projects)], id)
	if id%50000 == 7 {
		text = text + " " + rareWord
	}
	return text
}

func corpus(b *testing.B) string {
	b.Helper()
	dir := filepath.Join(os.TempDir(), fmt.Sprintf("mmemo-bench-%d", corpusSize))

	if info, err := os.Stat(store.LogPath(dir)); err == nil && info.Size() == int64(corpusSize)*rec.Len {
		return dir
	}
	if err := os.RemoveAll(dir); err != nil {
		b.Fatalf("clearing %s: %v", dir, err)
	}

	b.Logf("generating %d memories in %s, this happens once", corpusSize, dir)
	if _, err := store.Create(dir); err != nil {
		b.Fatalf("Create: %v", err)
	}
	writeLog(b, dir)
	writeTree(b, dir)

	opened, err := store.Open(dir)
	if err != nil {
		b.Fatalf("Open: %v", err)
	}
	if _, err := index.Open(dir).BuildDue(opened, corpusSize); err != nil {
		b.Fatalf("BuildDue: %v", err)
	}
	return dir
}

func writeLog(b *testing.B, dir string) {
	b.Helper()
	file, err := os.OpenFile(store.LogPath(dir), os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		b.Fatalf("opening the log: %v", err)
	}
	defer file.Close()

	writer := bufio.NewWriterSize(file, 1<<20)
	previous := rec.Genesis
	for id := range corpusSize {
		record := rec.Record{ID: id, Date: "2026-07-28", Salient: id%9973 == 0, Text: memoryText(id)}
		encoded, err := rec.Encode(record, previous)
		if err != nil {
			b.Fatalf("Encode %d: %v", id, err)
		}
		decoded, err := rec.Decode(encoded)
		if err != nil {
			b.Fatalf("Decode %d: %v", id, err)
		}
		previous = decoded.Hash
		if _, err := writer.Write(encoded); err != nil {
			b.Fatalf("writing record %d: %v", id, err)
		}
	}
	if err := writer.Flush(); err != nil {
		b.Fatalf("flushing the log: %v", err)
	}
}

func writeTree(b *testing.B, dir string) {
	b.Helper()
	levels := tree.Open(dir)
	for size := tree.MinBlock; size <= corpusSize; size *= 2 {
		for lo := 0; lo+size <= corpusSize; lo += size {
			block := tree.Block{Lo: lo, Hi: lo + size}
			node := tree.Node{
				Block:   block,
				Flag:    tree.FlagVerified,
				Salient: lo/9973 != (lo+size)/9973,
				Summary: fmt.Sprintf("memories %s: deploys, invoices and meetings across five projects", block),
			}
			if err := levels.Put(node); err != nil {
				b.Fatalf("Put %s: %v", block, err)
			}
		}
	}
}

func BenchmarkNote(b *testing.B) {
	dir := b.TempDir()
	opened, err := store.Create(dir)
	if err != nil {
		b.Fatalf("Create: %v", err)
	}

	id := 0
	for b.Loop() {
		if _, err := opened.Append("2026-07-28", false, memoryText(id)); err != nil {
			b.Fatalf("Append: %v", err)
		}
		id++
	}
}

func BenchmarkWake(b *testing.B) {
	dir := corpus(b)
	opened, err := store.Open(dir)
	if err != nil {
		b.Fatalf("Open: %v", err)
	}
	renderer := wake.New(opened, tree.Open(dir))

	for _, total := range snapshots {
		b.Run(fmt.Sprintf("%d_memories", total), func(b *testing.B) {
			for b.Loop() {
				lines, err := renderer.Render(total, budget)
				if err != nil {
					b.Fatalf("Render: %v", err)
				}
				if len(lines) > budget {
					b.Fatalf("%d lines exceeds the budget", len(lines))
				}
			}
		})
	}
}

func BenchmarkRecallIndexed(b *testing.B) {
	dir := corpus(b)
	opened, err := store.Open(dir)
	if err != nil {
		b.Fatalf("Open: %v", err)
	}
	searcher := index.Open(dir)

	for _, total := range snapshots {
		b.Run(fmt.Sprintf("%d_memories", total), func(b *testing.B) {
			for b.Loop() {
				hits, err := searcher.Query(opened, total, []string{rareWord}, 0, total, 20)
				if err != nil {
					b.Fatalf("Query: %v", err)
				}
				if len(hits) == 0 {
					b.Fatal("the rare term matched nothing")
				}
			}
		})
	}
}

func BenchmarkRecallRegex(b *testing.B) {
	dir := corpus(b)
	opened, err := store.Open(dir)
	if err != nil {
		b.Fatalf("Open: %v", err)
	}
	pattern := regexp.MustCompile("(?i)" + rareWord)

	for _, total := range snapshots {
		b.Run(fmt.Sprintf("%d_memories", total), func(b *testing.B) {
			for b.Loop() {
				matches := 0
				err := opened.ScanRange(0, total, func(record rec.Record) error {
					if pattern.MatchString(record.Text) {
						matches++
					}
					return nil
				})
				if err != nil {
					b.Fatalf("ScanRange: %v", err)
				}
				if matches == 0 {
					b.Fatal("the rare term matched nothing")
				}
			}
		})
	}
}

func BenchmarkVerifyChain(b *testing.B) {
	dir := corpus(b)
	opened, err := store.Open(dir)
	if err != nil {
		b.Fatalf("Open: %v", err)
	}

	b.Run("whole_log", func(b *testing.B) {
		for b.Loop() {
			if err := opened.VerifyChain(0); err != nil {
				b.Fatalf("VerifyChain: %v", err)
			}
		}
	})
	b.Run("from_anchor", func(b *testing.B) {
		for b.Loop() {
			if err := opened.VerifyChain(corpusSize - 1000); err != nil {
				b.Fatalf("VerifyChain: %v", err)
			}
		}
	})
}
