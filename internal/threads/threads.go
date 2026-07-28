package threads

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mateusfdl/mmemo/internal/rec"
)

const (
	FileName = "THREADS"

	Thread Kind = 'T'
	Pin    Kind = 'P'

	MaxThreads = 32
	MaxPins    = 24
)

var (
	ErrTooManyThreads = errors.New("too many open threads")
	ErrTooManyPins    = errors.New("too many pins")
	ErrNotFound       = errors.New("no such thread or pin")
	ErrCorruptEvent   = errors.New("corrupt thread event")
	ErrBadKind        = errors.New("a thread is either an open thread or a pin")
	ErrBadReference   = errors.New("references look like T7 or P3")
)

type Kind byte

func (k Kind) String() string {
	return string(byte(k))
}

type Item struct {
	Kind Kind
	ID   int
	Date string
	Text string
}

func (i Item) Reference() string {
	return fmt.Sprintf("%s%04d", i.Kind, i.ID)
}

func (i Item) Line() string {
	return fmt.Sprintf("%s %s %s", i.Reference(), i.Date, i.Text)
}

type State struct {
	Threads []Item
	Pins    []Item
	nextID  int
}

func (s State) list(kind Kind) []Item {
	if kind == Pin {
		return s.Pins
	}
	return s.Threads
}

type Store struct {
	dir string
}

func Open(dir string) *Store {
	return &Store{dir: dir}
}

func (s *Store) path() string {
	return filepath.Join(s.dir, FileName)
}

func ParseReference(text string) (Kind, int, error) {
	if len(text) < 2 {
		return 0, 0, fmt.Errorf("%q: %w", text, ErrBadReference)
	}
	kind, err := parseKind(text[0])
	if err != nil {
		return 0, 0, fmt.Errorf("%q: %w", text, ErrBadReference)
	}
	id, err := strconv.Atoi(text[1:])
	if err != nil || id < 0 {
		return 0, 0, fmt.Errorf("%q: %w", text, ErrBadReference)
	}
	return kind, id, nil
}

func parseKind(letter byte) (Kind, error) {
	switch Kind(letter) {
	case Thread:
		return Thread, nil
	case Pin:
		return Pin, nil
	default:
		return 0, ErrBadKind
	}
}

func (s *Store) Load() (State, error) {
	body, err := os.ReadFile(s.path())
	if errors.Is(err, fs.ErrNotExist) {
		return State{}, nil
	}
	if err != nil {
		return State{}, fmt.Errorf("reading %s: %w", s.path(), err)
	}
	return replay(body)
}

func replay(body []byte) (State, error) {
	lines := bytes.Split(body, []byte("\n"))
	if len(lines) > 0 {
		lines = lines[:len(lines)-1]
	}

	state := State{}
	for number, raw := range lines {
		event, add, err := parseEvent(string(raw))
		if err != nil {
			return State{}, fmt.Errorf("%s line %d: %w", FileName, number+1, err)
		}
		if event.ID >= state.nextID {
			state.nextID = event.ID + 1
		}
		if add {
			state.push(event)
			continue
		}
		state.drop(event.Kind, event.ID)
	}
	return state, nil
}

func (s *State) push(item Item) {
	if item.Kind == Pin {
		s.Pins = append(s.Pins, item)
		return
	}
	s.Threads = append(s.Threads, item)
}

func (s *State) drop(kind Kind, id int) bool {
	live := s.list(kind)
	for at, item := range live {
		if item.ID != id {
			continue
		}
		live = append(live[:at], live[at+1:]...)
		if kind == Pin {
			s.Pins = live
		} else {
			s.Threads = live
		}
		return true
	}
	return false
}

func parseEvent(line string) (Item, bool, error) {
	if len(line) < 4 {
		return Item{}, false, fmt.Errorf("%q: %w", line, ErrCorruptEvent)
	}
	add := line[0] == '+'
	if !add && line[0] != '-' {
		return Item{}, false, fmt.Errorf("%q: %w", line, ErrCorruptEvent)
	}
	kind, err := parseKind(line[1])
	if err != nil {
		return Item{}, false, fmt.Errorf("%q: %w", line, ErrCorruptEvent)
	}

	rest := line[2:]
	reference, rest, found := strings.Cut(rest, " ")
	if !found {
		return Item{}, false, fmt.Errorf("%q: %w", line, ErrCorruptEvent)
	}
	id, err := strconv.Atoi(reference)
	if err != nil || id < 0 {
		return Item{}, false, fmt.Errorf("%q: %w", line, ErrCorruptEvent)
	}

	date, text, hasText := strings.Cut(rest, " ")
	if err := rec.ValidDate(date); err != nil {
		return Item{}, false, fmt.Errorf("%q: %w", line, ErrCorruptEvent)
	}
	if add != hasText {
		return Item{}, false, fmt.Errorf("%q: %w", line, ErrCorruptEvent)
	}
	if add {
		cleaned, err := rec.CleanText(text)
		if err != nil {
			return Item{}, false, fmt.Errorf("%q: %w", line, ErrCorruptEvent)
		}
		text = cleaned
	}
	return Item{Kind: kind, ID: id, Date: date, Text: text}, add, nil
}

func (s *Store) Add(kind Kind, date, text string) (Item, error) {
	if kind != Thread && kind != Pin {
		return Item{}, ErrBadKind
	}
	if err := rec.ValidDate(date); err != nil {
		return Item{}, fmt.Errorf("date %q: %w", date, err)
	}
	cleaned, err := rec.CleanText(text)
	if err != nil {
		return Item{}, err
	}

	state, err := s.reload()
	if err != nil {
		return Item{}, err
	}
	if kind == Thread && len(state.Threads) >= MaxThreads {
		return Item{}, fmt.Errorf("%d are open: %w", len(state.Threads), ErrTooManyThreads)
	}
	if kind == Pin && len(state.Pins) >= MaxPins {
		return Item{}, fmt.Errorf("%d are pinned: %w", len(state.Pins), ErrTooManyPins)
	}

	item := Item{Kind: kind, ID: state.nextID, Date: date, Text: cleaned}
	if err := s.append(fmt.Sprintf("+%s%d %s %s", kind, item.ID, date, cleaned)); err != nil {
		return Item{}, err
	}
	return item, nil
}

func (s *Store) Remove(kind Kind, id int, date string) (Item, error) {
	if kind != Thread && kind != Pin {
		return Item{}, ErrBadKind
	}
	if err := rec.ValidDate(date); err != nil {
		return Item{}, fmt.Errorf("date %q: %w", date, err)
	}

	state, err := s.reload()
	if err != nil {
		return Item{}, err
	}
	for _, item := range state.list(kind) {
		if item.ID != id {
			continue
		}
		if err := s.append(fmt.Sprintf("-%s%d %s", kind, id, date)); err != nil {
			return Item{}, err
		}
		return item, nil
	}
	return Item{}, fmt.Errorf("%s%04d: %w", kind, id, ErrNotFound)
}

func (s *Store) reload() (State, error) {
	if err := s.repair(); err != nil {
		return State{}, err
	}
	return s.Load()
}

func (s *Store) repair() error {
	body, err := os.ReadFile(s.path())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading %s: %w", s.path(), err)
	}
	if len(body) == 0 || body[len(body)-1] == '\n' {
		return nil
	}
	whole := bytes.LastIndexByte(body, '\n') + 1
	if err := os.Truncate(s.path(), int64(whole)); err != nil {
		return fmt.Errorf("truncating the partial line of %s: %w", s.path(), err)
	}
	return nil
}

func (s *Store) append(line string) error {
	file, err := os.OpenFile(s.path(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("opening %s: %w", s.path(), err)
	}
	if _, err := file.WriteString(line + "\n"); err != nil {
		file.Close()
		return fmt.Errorf("appending to %s: %w", s.path(), err)
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return fmt.Errorf("syncing %s: %w", s.path(), err)
	}
	return file.Close()
}
