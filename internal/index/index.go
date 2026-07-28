package index

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	DirName = "INDEX"
	prefix  = "seg-"

	scale        = 1 << 16
	commonHalves = 2
)

type Hit struct {
	ID    int
	Score int64
}

type Index struct {
	dir string
}

func Open(dir string) *Index {
	return &Index{dir: dir}
}

func (x *Index) path() string {
	return filepath.Join(x.dir, DirName)
}

func (x *Index) segmentPath(lo int) string {
	return filepath.Join(x.path(), fmt.Sprintf("%s%08d", prefix, lo))
}

func (x *Index) Covered() (int, error) {
	entries, err := os.ReadDir(x.path())
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("reading %s: %w", x.path(), err)
	}

	found := make(map[int]bool)
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		lo, err := strconv.Atoi(strings.TrimPrefix(name, prefix))
		if err != nil || lo%SegSize != 0 {
			continue
		}
		found[lo] = true
	}

	covered := 0
	for found[covered] {
		covered += SegSize
	}
	return covered, nil
}

func (x *Index) BuildDue(records Records, total int) (int, error) {
	covered, err := x.Covered()
	if err != nil {
		return 0, err
	}
	built := 0
	for covered+SegSize <= total {
		if err := x.writeSegment(records, covered); err != nil {
			return built, err
		}
		covered += SegSize
		built++
	}
	return built, nil
}

func (x *Index) Rebuild(records Records, total int) error {
	if err := os.RemoveAll(x.path()); err != nil {
		return fmt.Errorf("clearing %s: %w", x.path(), err)
	}
	_, err := x.BuildDue(records, total)
	return err
}

func (x *Index) writeSegment(records Records, lo int) error {
	body, err := buildSegment(records, lo)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(x.path(), 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", x.path(), err)
	}

	temporary := filepath.Join(x.path(), ".building")
	file, err := os.OpenFile(temporary, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("creating %s: %w", temporary, err)
	}
	if _, err := file.Write(body); err != nil {
		file.Close()
		return fmt.Errorf("writing %s: %w", temporary, err)
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return fmt.Errorf("syncing %s: %w", temporary, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("closing %s: %w", temporary, err)
	}
	if err := os.Rename(temporary, x.segmentPath(lo)); err != nil {
		return fmt.Errorf("publishing %s: %w", x.segmentPath(lo), err)
	}
	return nil
}

type tailDoc struct {
	id     int
	length int
	counts map[string]int
}

func (x *Index) Query(records Records, total int, query []string, rangeLo, rangeHi, want int) ([]Hit, error) {
	terms := queryTerms(query)
	if len(terms) == 0 || total == 0 || rangeLo >= rangeHi {
		return nil, nil
	}

	covered, err := x.Covered()
	if err != nil {
		return nil, err
	}
	if covered > total {
		covered = total
	}

	segments, err := x.openSegments(covered)
	if err != nil {
		return nil, err
	}
	defer func() {
		for _, part := range segments {
			part.Close()
		}
	}()

	tail, tailTokens, err := readTail(records, covered, total)
	if err != nil {
		return nil, err
	}

	totalTokens := int64(tailTokens)
	for _, part := range segments {
		totalTokens += int64(part.totalTokens)
	}

	entries := make([]map[int]termEntry, len(terms))
	frequency := make([]int, len(terms))
	for i, term := range terms {
		entries[i] = make(map[int]termEntry, len(segments))
		for s, part := range segments {
			entry, found, err := part.lookup(term)
			if err != nil {
				return nil, err
			}
			if found {
				entries[i][s] = entry
				frequency[i] += entry.df
			}
		}
		for _, doc := range tail {
			if doc.counts[term] > 0 {
				frequency[i]++
			}
		}
	}

	selective := false
	for i := range terms {
		if frequency[i] > 0 && frequency[i]*commonHalves <= total {
			selective = true
		}
	}

	scores := make(map[int]int64)
	for i, term := range terms {
		if frequency[i] == 0 {
			continue
		}
		if selective && frequency[i]*commonHalves > total {
			continue
		}
		weight := idf(total, frequency[i])

		for s, entry := range entries[i] {
			part := segments[s]
			list, err := part.postings(entry)
			if err != nil {
				return nil, err
			}
			for _, item := range list {
				length, err := part.docLength(item.doc)
				if err != nil {
					return nil, err
				}
				id := part.lo + item.doc
				scores[id] += weight * saturation(item.tf, length, totalTokens, int64(total)) / scale
			}
		}
		for _, doc := range tail {
			tf := doc.counts[term]
			if tf == 0 {
				continue
			}
			scores[doc.id] += weight * saturation(tf, doc.length, totalTokens, int64(total)) / scale
		}
	}

	hits := make([]Hit, 0, len(scores))
	for id, score := range scores {
		if id < rangeLo || id >= rangeHi {
			continue
		}
		hits = append(hits, Hit{ID: id, Score: score})
	}
	sort.Slice(hits, func(a, b int) bool {
		if hits[a].Score != hits[b].Score {
			return hits[a].Score > hits[b].Score
		}
		return hits[a].ID > hits[b].ID
	})
	if want > 0 && len(hits) > want {
		hits = hits[:want]
	}
	return hits, nil
}

func (x *Index) openSegments(covered int) ([]*segment, error) {
	var segments []*segment
	for lo := 0; lo < covered; lo += SegSize {
		part, err := openSegment(x.segmentPath(lo))
		if err != nil {
			for _, open := range segments {
				open.Close()
			}
			return nil, err
		}
		segments = append(segments, part)
	}
	return segments, nil
}

func readTail(records Records, covered, total int) ([]tailDoc, int, error) {
	if covered >= total {
		return nil, 0, nil
	}
	docs, err := records.Slice(covered, total)
	if err != nil {
		return nil, 0, err
	}

	tail := make([]tailDoc, 0, len(docs))
	tokenCount := 0
	for _, doc := range docs {
		tokens := Tokens(doc.Text)
		counts := make(map[string]int, len(tokens))
		for _, token := range tokens {
			counts[token]++
		}
		tokenCount += len(tokens)
		tail = append(tail, tailDoc{id: doc.ID, length: len(tokens), counts: counts})
	}
	return tail, tokenCount, nil
}

func queryTerms(query []string) []string {
	seen := make(map[string]bool)
	var terms []string
	for _, raw := range query {
		for _, token := range Tokens(raw) {
			if seen[token] {
				continue
			}
			seen[token] = true
			terms = append(terms, token)
		}
	}
	return terms
}

func idf(total, frequency int) int64 {
	ratio := (float64(total)-float64(frequency)+0.5)/(float64(frequency)+0.5) + 1
	return int64(math.Log(ratio) * scale)
}

func saturation(tf, length int, totalTokens, docs int64) int64 {
	if totalTokens <= 0 {
		return 0
	}
	frequency := int64(tf)
	numerator := 22 * totalTokens * frequency * scale
	denominator := 10*totalTokens*frequency + 3*totalTokens + 9*int64(length)*docs
	if denominator <= 0 {
		return 0
	}
	return numerator / denominator
}
