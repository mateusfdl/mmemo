package tree

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/mateusfdl/mmemo/internal/rec"
)

const (
	RecLen   = 285
	MinBlock = 16
	DirName  = "TREE"

	FlagVerified  = '.'
	FlagWarned    = '!'
	FlagConfirmed = '+'

	salienceOff = 2
	summaryOff  = 4
)

var (
	ErrBadBlock       = errors.New("not a block: blocks are aligned power-of-two ranges")
	ErrBadFlag        = errors.New("a summary is unreviewed, warned or confirmed")
	ErrNoSummary      = errors.New("no summary for that block")
	ErrNapOutOfOrder  = errors.New("blocks are compressed in order")
	ErrCorruptSummary = errors.New("corrupt summary record")
)

type Block struct {
	Lo int
	Hi int
}

func (b Block) Size() int {
	return b.Hi - b.Lo
}

func (b Block) String() string {
	return fmt.Sprintf("%d-%d", b.Lo, b.Hi-1)
}

func (b Block) validate() error {
	size := b.Size()
	if size < 2 || size&(size-1) != 0 || b.Lo < 0 || b.Lo%size != 0 {
		return ErrBadBlock
	}
	return nil
}

func ParseBlock(text string) (Block, error) {
	loText, hiText, found := strings.Cut(text, "-")
	if !found {
		return Block{}, fmt.Errorf("%q: %w", text, ErrBadBlock)
	}
	lo, loErr := strconv.Atoi(loText)
	hi, hiErr := strconv.Atoi(hiText)
	if loErr != nil || hiErr != nil || lo < 0 || hi < lo {
		return Block{}, fmt.Errorf("%q: %w", text, ErrBadBlock)
	}
	block := Block{Lo: lo, Hi: hi + 1}
	if err := block.validate(); err != nil {
		return Block{}, fmt.Errorf("%q: %w", text, err)
	}
	return block, nil
}

type Node struct {
	Block   Block
	Flag    byte
	Salient bool
	Summary string
}

type Tree struct {
	dir string
}

func Open(dir string) *Tree {
	return &Tree{dir: dir}
}

func (t *Tree) levelPath(size int) string {
	return filepath.Join(t.dir, DirName, strconv.Itoa(size))
}

func (t *Tree) levelCount(size int) (int, error) {
	info, err := os.Stat(t.levelPath(size))
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("sizing %s: %w", t.levelPath(size), err)
	}
	return int(info.Size() / RecLen), nil
}

func (t *Tree) Get(block Block) (Node, error) {
	if err := block.validate(); err != nil {
		return Node{}, fmt.Errorf("block %s: %w", block, err)
	}
	if block.Size() < MinBlock {
		return Node{}, fmt.Errorf("block %s is below the summary floor: %w", block, ErrNoSummary)
	}

	file, err := os.Open(t.levelPath(block.Size()))
	if errors.Is(err, fs.ErrNotExist) {
		return Node{}, fmt.Errorf("block %s: %w", block, ErrNoSummary)
	}
	if err != nil {
		return Node{}, fmt.Errorf("opening %s: %w", t.levelPath(block.Size()), err)
	}
	defer file.Close()

	buf := make([]byte, RecLen)
	read, _ := file.ReadAt(buf, int64(block.Lo/block.Size())*RecLen)
	if read < RecLen {
		return Node{}, fmt.Errorf("block %s: %w", block, ErrNoSummary)
	}
	return decodeNode(block, buf)
}

func (t *Tree) Put(node Node) error {
	if err := node.Block.validate(); err != nil {
		return fmt.Errorf("block %s: %w", node.Block, err)
	}
	if node.Block.Size() < MinBlock {
		return fmt.Errorf("block %s is smaller than %d memories: %w", node.Block, MinBlock, ErrBadBlock)
	}
	buf, err := encodeNode(node)
	if err != nil {
		return err
	}

	path := t.levelPath(node.Block.Size())
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", filepath.Dir(path), err)
	}
	if err := repair(path); err != nil {
		return err
	}
	have, err := t.levelCount(node.Block.Size())
	if err != nil {
		return err
	}
	if have != node.Block.Lo/node.Block.Size() {
		return fmt.Errorf("block %s: %w", node.Block, ErrNapOutOfOrder)
	}

	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("opening %s: %w", path, err)
	}
	if _, err := file.Write(buf); err != nil {
		file.Close()
		return fmt.Errorf("appending to %s: %w", path, err)
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return fmt.Errorf("syncing %s: %w", path, err)
	}
	return file.Close()
}

func (t *Tree) SetFlag(block Block, flag byte) error {
	if !validFlag(flag) {
		return fmt.Errorf("flag %q: %w", flag, ErrBadFlag)
	}
	if _, err := t.Get(block); err != nil {
		return err
	}

	path := t.levelPath(block.Size())
	file, err := os.OpenFile(path, os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("opening %s: %w", path, err)
	}
	if _, err := file.WriteAt([]byte{flag}, int64(block.Lo/block.Size())*RecLen); err != nil {
		file.Close()
		return fmt.Errorf("writing the flag of %s: %w", block, err)
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return fmt.Errorf("syncing %s: %w", path, err)
	}
	return file.Close()
}

func (t *Tree) Walk(visit func(Node) error) error {
	entries, err := os.ReadDir(filepath.Join(t.dir, DirName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading %s: %w", filepath.Join(t.dir, DirName), err)
	}

	sizes := make([]int, 0, len(entries))
	for _, entry := range entries {
		size, err := strconv.Atoi(entry.Name())
		if err != nil || size < MinBlock {
			continue
		}
		sizes = append(sizes, size)
	}
	sort.Ints(sizes)

	for _, size := range sizes {
		body, err := os.ReadFile(t.levelPath(size))
		if err != nil {
			return fmt.Errorf("reading %s: %w", t.levelPath(size), err)
		}
		for offset := 0; offset+RecLen <= len(body); offset += RecLen {
			position := offset / RecLen
			block := Block{Lo: position * size, Hi: (position + 1) * size}
			node, err := decodeNode(block, body[offset:offset+RecLen])
			if err != nil {
				return err
			}
			if err := visit(node); err != nil {
				return err
			}
		}
	}
	return nil
}

func (t *Tree) Pending(total, atMost int) ([]Block, error) {
	var todo []Block
	for size := MinBlock; size <= total; size *= 2 {
		have, err := t.levelCount(size)
		if err != nil {
			return nil, err
		}
		for k := have; k < total/size; k++ {
			todo = append(todo, Block{Lo: k * size, Hi: (k + 1) * size})
			if atMost > 0 && len(todo) >= atMost {
				return todo, nil
			}
		}
	}
	return todo, nil
}

func (t *Tree) PendingCount(total int) (int, error) {
	count := 0
	for size := MinBlock; size <= total; size *= 2 {
		have, err := t.levelCount(size)
		if err != nil {
			return 0, err
		}
		if missing := total/size - have; missing > 0 {
			count += missing
		}
	}
	return count, nil
}

func (t *Tree) Forget(block Block, total int) ([]Block, error) {
	if _, err := t.Get(block); err != nil {
		return nil, err
	}

	var dropped []Block
	for size := block.Size(); size <= total; size *= 2 {
		first := block.Lo / size
		have, err := t.levelCount(size)
		if err != nil {
			return nil, err
		}
		if have <= first {
			continue
		}
		for k := first; k < have; k++ {
			dropped = append(dropped, Block{Lo: k * size, Hi: (k + 1) * size})
		}
		if err := os.Truncate(t.levelPath(size), int64(first)*RecLen); err != nil {
			return nil, fmt.Errorf("truncating %s: %w", t.levelPath(size), err)
		}
	}
	return dropped, nil
}

func validFlag(flag byte) bool {
	switch flag {
	case FlagVerified, FlagWarned, FlagConfirmed:
		return true
	default:
		return false
	}
}

func encodeNode(node Node) ([]byte, error) {
	if !validFlag(node.Flag) {
		return nil, fmt.Errorf("flag %q: %w", node.Flag, ErrBadFlag)
	}
	summary, err := rec.CleanText(node.Summary)
	if err != nil {
		return nil, err
	}

	buf := make([]byte, RecLen)
	for i := range buf {
		buf[i] = ' '
	}
	buf[0] = node.Flag
	buf[salienceOff] = salienceByte(node.Salient)
	copy(buf[summaryOff:], summary)
	buf[RecLen-1] = '\n'
	return buf, nil
}

func decodeNode(block Block, buf []byte) (Node, error) {
	if buf[1] != ' ' || buf[3] != ' ' || buf[RecLen-1] != '\n' {
		return Node{}, fmt.Errorf("block %s framing: %w", block, ErrCorruptSummary)
	}
	if !validFlag(buf[0]) {
		return Node{}, fmt.Errorf("block %s flag %q: %w", block, buf[0], ErrCorruptSummary)
	}
	if buf[salienceOff] != '0' && buf[salienceOff] != '1' {
		return Node{}, fmt.Errorf("block %s salience %q: %w", block, buf[salienceOff], ErrCorruptSummary)
	}
	summary, err := rec.ReadPadded(buf[summaryOff : RecLen-1])
	if err != nil {
		return Node{}, fmt.Errorf("block %s summary (%v): %w", block, err, ErrCorruptSummary)
	}
	return Node{
		Block:   block,
		Flag:    buf[0],
		Salient: buf[salienceOff] == '1',
		Summary: summary,
	}, nil
}

func repair(path string) error {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("sizing %s: %w", path, err)
	}
	partial := info.Size() % RecLen
	if partial == 0 {
		return nil
	}
	if err := os.Truncate(path, info.Size()-partial); err != nil {
		return fmt.Errorf("truncating the partial record of %s: %w", path, err)
	}
	return nil
}

func salienceByte(salient bool) byte {
	if salient {
		return '1'
	}
	return '0'
}
