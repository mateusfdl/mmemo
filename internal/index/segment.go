package index

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"sort"

	"github.com/mateusfdl/mmemo/internal/rec"
)

const (
	SegSize = 8192

	magic     = "MMIX1"
	version   = 1
	headerLen = 36

	entryFixed  = 13
	entryWindow = 1 + MaxTokenBytes + 12
)

var ErrSegmentCorrupt = errors.New("corrupt index segment")

type Records interface {
	Slice(lo, hi int) ([]rec.Record, error)
}

type posting struct {
	doc int
	tf  int
}

type termEntry struct {
	df          int
	postingsOff int
	postingsLen int
}

func buildSegment(records Records, lo int) ([]byte, error) {
	docs, err := records.Slice(lo, lo+SegSize)
	if err != nil {
		return nil, err
	}
	if len(docs) != SegSize {
		return nil, fmt.Errorf("segment at %d holds %d records: %w", lo, len(docs), ErrSegmentCorrupt)
	}

	doclens := make([]uint16, len(docs))
	totalTokens := 0
	postings := make(map[string][]posting)
	for i, doc := range docs {
		tokens := Tokens(doc.Text)
		doclens[i] = uint16(min(len(tokens), 65535))
		totalTokens += int(doclens[i])

		counts := make(map[string]int, len(tokens))
		for _, token := range tokens {
			counts[token]++
		}
		for token, tf := range counts {
			postings[token] = append(postings[token], posting{doc: i, tf: tf})
		}
	}

	terms := make([]string, 0, len(postings))
	for term := range postings {
		terms = append(terms, term)
	}
	sort.Strings(terms)

	doclensOff := headerLen
	termtabOff := doclensOff + 2*len(docs)
	termsOff := termtabOff + 4*len(terms)
	termsSize := 0
	for _, term := range terms {
		termsSize += entryFixed + len(term)
	}

	out := make([]byte, termsOff+termsSize)
	copy(out, magic)
	out[5] = version
	binary.LittleEndian.PutUint32(out[8:], uint32(lo))
	binary.LittleEndian.PutUint32(out[12:], uint32(len(docs)))
	binary.LittleEndian.PutUint32(out[16:], uint32(len(terms)))
	binary.LittleEndian.PutUint32(out[20:], uint32(totalTokens))
	binary.LittleEndian.PutUint32(out[24:], uint32(doclensOff))
	binary.LittleEndian.PutUint32(out[28:], uint32(termtabOff))
	binary.LittleEndian.PutUint32(out[32:], uint32(termsOff))

	for i, length := range doclens {
		binary.LittleEndian.PutUint16(out[doclensOff+2*i:], length)
	}

	entryOff := termsOff
	postingsOff := termsOff + termsSize
	for i, term := range terms {
		encoded := encodePostings(postings[term])
		binary.LittleEndian.PutUint32(out[termtabOff+4*i:], uint32(entryOff))

		out[entryOff] = byte(len(term))
		copy(out[entryOff+1:], term)
		cursor := entryOff + 1 + len(term)
		binary.LittleEndian.PutUint32(out[cursor:], uint32(len(postings[term])))
		binary.LittleEndian.PutUint32(out[cursor+4:], uint32(postingsOff))
		binary.LittleEndian.PutUint32(out[cursor+8:], uint32(len(encoded)))

		out = append(out, encoded...)
		entryOff += entryFixed + len(term)
		postingsOff += len(encoded)
	}
	return out, nil
}

func encodePostings(list []posting) []byte {
	out := make([]byte, 0, 2*len(list))
	previous := 0
	for _, item := range list {
		out = binary.AppendUvarint(out, uint64(item.doc-previous))
		out = binary.AppendUvarint(out, uint64(item.tf))
		previous = item.doc
	}
	return out
}

func decodePostings(buf []byte) ([]posting, error) {
	var list []posting
	doc := 0
	for len(buf) > 0 {
		gap, read := binary.Uvarint(buf)
		if read <= 0 {
			return nil, fmt.Errorf("posting gap: %w", ErrSegmentCorrupt)
		}
		buf = buf[read:]
		tf, read := binary.Uvarint(buf)
		if read <= 0 {
			return nil, fmt.Errorf("posting frequency: %w", ErrSegmentCorrupt)
		}
		buf = buf[read:]
		doc += int(gap)
		list = append(list, posting{doc: doc, tf: int(tf)})
	}
	return list, nil
}

type segment struct {
	file        *os.File
	path        string
	lo          int
	docCount    int
	termCount   int
	totalTokens int
	doclensOff  int
	termtabOff  int
	doclens     []int
}

func openSegment(path string) (*segment, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", path, err)
	}

	head := make([]byte, headerLen)
	if _, err := file.ReadAt(head, 0); err != nil {
		file.Close()
		return nil, fmt.Errorf("reading the header of %s: %w", path, err)
	}
	if string(head[:5]) != magic || head[5] != version {
		file.Close()
		return nil, fmt.Errorf("%s: %w", path, ErrSegmentCorrupt)
	}

	return &segment{
		file:        file,
		path:        path,
		lo:          int(binary.LittleEndian.Uint32(head[8:])),
		docCount:    int(binary.LittleEndian.Uint32(head[12:])),
		termCount:   int(binary.LittleEndian.Uint32(head[16:])),
		totalTokens: int(binary.LittleEndian.Uint32(head[20:])),
		doclensOff:  int(binary.LittleEndian.Uint32(head[24:])),
		termtabOff:  int(binary.LittleEndian.Uint32(head[28:])),
	}, nil
}

func (s *segment) Close() error {
	return s.file.Close()
}

func (s *segment) lookup(term string) (termEntry, bool, error) {
	low, high := 0, s.termCount
	for low < high {
		mid := (low + high) / 2
		name, _, err := s.termAt(mid)
		if err != nil {
			return termEntry{}, false, err
		}
		if name < term {
			low = mid + 1
		} else {
			high = mid
		}
	}
	if low >= s.termCount {
		return termEntry{}, false, nil
	}
	name, entry, err := s.termAt(low)
	if err != nil {
		return termEntry{}, false, err
	}
	if name != term {
		return termEntry{}, false, nil
	}
	return entry, true, nil
}

func (s *segment) termAt(position int) (string, termEntry, error) {
	pointer := make([]byte, 4)
	if _, err := s.file.ReadAt(pointer, int64(s.termtabOff+4*position)); err != nil {
		return "", termEntry{}, fmt.Errorf("reading the term table of %s: %w", s.path, err)
	}
	offset := int64(binary.LittleEndian.Uint32(pointer))

	window := make([]byte, entryWindow)
	read, err := s.file.ReadAt(window, offset)
	if read < entryFixed {
		return "", termEntry{}, fmt.Errorf("reading a term of %s (%v): %w", s.path, err, ErrSegmentCorrupt)
	}
	length := int(window[0])
	if length == 0 || 1+length+12 > read {
		return "", termEntry{}, fmt.Errorf("term length %d in %s: %w", length, s.path, ErrSegmentCorrupt)
	}

	name := string(window[1 : 1+length])
	cursor := 1 + length
	return name, termEntry{
		df:          int(binary.LittleEndian.Uint32(window[cursor:])),
		postingsOff: int(binary.LittleEndian.Uint32(window[cursor+4:])),
		postingsLen: int(binary.LittleEndian.Uint32(window[cursor+8:])),
	}, nil
}

func (s *segment) postings(entry termEntry) ([]posting, error) {
	buf := make([]byte, entry.postingsLen)
	if _, err := s.file.ReadAt(buf, int64(entry.postingsOff)); err != nil {
		return nil, fmt.Errorf("reading postings of %s: %w", s.path, err)
	}
	return decodePostings(buf)
}

func (s *segment) docLength(local int) (int, error) {
	if s.doclens == nil {
		buf := make([]byte, 2*s.docCount)
		if _, err := s.file.ReadAt(buf, int64(s.doclensOff)); err != nil {
			return 0, fmt.Errorf("reading document lengths of %s: %w", s.path, err)
		}
		s.doclens = make([]int, s.docCount)
		for i := range s.doclens {
			s.doclens[i] = int(binary.LittleEndian.Uint16(buf[2*i:]))
		}
	}
	if local < 0 || local >= len(s.doclens) {
		return 0, fmt.Errorf("document %d of %s: %w", local, s.path, ErrSegmentCorrupt)
	}
	return s.doclens[local], nil
}
