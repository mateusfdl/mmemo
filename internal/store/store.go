package store

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/mateusfdl/mmemo/internal/fslock"
	"github.com/mateusfdl/mmemo/internal/rec"
)

const (
	LogName   = "LOG"
	scanBatch = 4096
)

var (
	ErrNotInitialized = errors.New("no memory here")
	ErrMemoryNotFound = errors.New("no such memory")
	ErrBadRange       = errors.New("invalid record range")
	ErrTornTail       = errors.New("the log ends with a partial record")

	errStopScan = errors.New("scan finished early")
)

type Store struct {
	dir string
}

func Create(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("creating %s: %w", dir, err)
	}

	file, err := os.OpenFile(LogPath(dir), os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, fmt.Errorf("creating %s: %w", LogPath(dir), err)
	}

	if err := file.Close(); err != nil {
		return nil, fmt.Errorf("closing %s: %w", LogPath(dir), err)
	}

	return &Store{dir: dir}, nil
}

func Open(dir string) (*Store, error) {
	info, err := os.Stat(LogPath(dir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s: %w", dir, ErrNotInitialized)
	}
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", LogPath(dir), err)
	}

	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a file: %w", LogPath(dir), ErrNotInitialized)
	}

	return &Store{dir: dir}, nil
}

func LogPath(dir string) string {
	return filepath.Join(dir, LogName)
}

func (s *Store) Dir() string {
	return s.dir
}

func (s *Store) LogPath() string {
	return LogPath(s.dir)
}

func (s *Store) Count() (int, error) {
	info, err := os.Stat(s.LogPath())
	if err != nil {
		return 0, fmt.Errorf("sizing %s: %w", s.LogPath(), err)
	}

	return int(info.Size() / rec.Len), nil
}

func (s *Store) Get(id int) (rec.Record, error) {
	records, err := s.Slice(id, id+1)
	if err != nil {
		return rec.Record{}, err
	}

	return records[0], nil
}

func (s *Store) Slice(lo, hi int) ([]rec.Record, error) {
	if lo < 0 || hi < lo {
		return nil, fmt.Errorf("range %d-%d: %w", lo, hi, ErrBadRange)
	}
	if lo == hi {
		return nil, nil
	}

	file, err := os.Open(s.LogPath())
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", s.LogPath(), err)
	}

	defer file.Close()

	buf := make([]byte, (hi-lo)*rec.Len)

	read, err := file.ReadAt(buf, rec.Offset(lo))
	if read < len(buf) {
		if err == nil || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, fmt.Errorf("records %d-%d: %w", lo, hi-1, ErrMemoryNotFound)
		}

		return nil, fmt.Errorf("reading %s: %w", s.LogPath(), err)
	}

	return decodeAll(buf)
}

func (s *Store) Scan(visit func(rec.Record) error) error {
	return s.ScanFrom(0, visit)
}

func (s *Store) ScanFrom(from int, visit func(rec.Record) error) error {
	if from < 0 {
		return fmt.Errorf("start %d: %w", from, ErrBadRange)
	}

	file, err := os.Open(s.LogPath())
	if err != nil {
		return fmt.Errorf("opening %s: %w", s.LogPath(), err)
	}

	defer file.Close()

	if _, err := file.Seek(rec.Offset(from), io.SeekStart); err != nil {
		return fmt.Errorf("seeking to #%d in %s: %w", from, s.LogPath(), err)
	}

	buf := make([]byte, scanBatch*rec.Len)
	for {
		read, err := io.ReadFull(file, buf)

		if read >= rec.Len {
			records, decodeErr := decodeAll(buf[:read-read%rec.Len])
			if decodeErr != nil {
				return decodeErr
			}

			for _, r := range records {
				if visitErr := visit(r); visitErr != nil {
					return visitErr
				}
			}
		}

		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("reading %s: %w", s.LogPath(), err)
		}
	}
}

func (s *Store) DateRange(since, until string) (int, int, error) {
	for _, date := range []string{since, until} {
		if date == "" {
			continue
		}
		if err := rec.ValidDate(date); err != nil {
			return 0, 0, fmt.Errorf("date %q: %w", date, err)
		}
	}

	count, err := s.Count()
	if err != nil {
		return 0, 0, err
	}

	lo := 0
	if since != "" {
		lo, err = s.searchDate(count, func(date string) bool { return date >= since })
		if err != nil {
			return 0, 0, err
		}
	}

	hi := count
	if until != "" {
		hi, err = s.searchDate(count, func(date string) bool { return date > until })
		if err != nil {
			return 0, 0, err
		}
	}

	if hi < lo {
		hi = lo
	}

	return lo, hi, nil
}

func (s *Store) searchDate(count int, reached func(date string) bool) (int, error) {
	lo, hi := 0, count

	for lo < hi {
		mid := (lo + hi) / 2
		record, err := s.Get(mid)
		if err != nil {
			return 0, err
		}
		if reached(record.Date) {
			hi = mid
		} else {
			lo = mid + 1
		}
	}

	return lo, nil
}

func (s *Store) VerifyChain(from int) error {
	if from < 0 {
		return fmt.Errorf("start %d: %w", from, ErrBadRange)
	}

	count, err := s.Count()
	if err != nil {
		return err
	}

	if from > count {
		return fmt.Errorf("memory #%d: %w", from, ErrMemoryNotFound)
	}

	prev := rec.Genesis
	if from > 0 {
		anchor, err := s.Get(from - 1)
		if err != nil {
			return fmt.Errorf("reading the anchor before #%d: %w", from, err)
		}

		prev = anchor.Hash
	}

	err = s.ScanFrom(from, func(r rec.Record) error {
		if err := rec.Verify(r, prev); err != nil {
			return err
		}

		prev = r.Hash

		return nil
	})
	if err != nil {
		return err
	}

	return s.checkTail()
}

func (s *Store) checkTail() error {
	info, err := os.Stat(s.LogPath())
	if err != nil {
		return fmt.Errorf("sizing %s: %w", s.LogPath(), err)
	}

	partial := info.Size() % rec.Len
	if partial != 0 {
		return fmt.Errorf("%d trailing bytes: %w", partial, ErrTornTail)
	}

	return nil
}

func (s *Store) ScanRange(lo, hi int, visit func(rec.Record) error) error {
	if lo < 0 || hi < lo {
		return fmt.Errorf("range %d-%d: %w", lo, hi, ErrBadRange)
	}
	if lo == hi {
		return nil
	}
	err := s.ScanFrom(lo, func(record rec.Record) error {
		if record.ID >= hi {
			return errStopScan
		}
		return visit(record)
	})
	if errors.Is(err, errStopScan) {
		return nil
	}

	return err
}

func (s *Store) WithLock(action func() error) error {
	lock, err := fslock.Acquire(s.dir)
	if err != nil {
		return err
	}
	actionErr := action()
	releaseErr := lock.Release()
	if actionErr != nil {
		return actionErr
	}
	return releaseErr
}

func (s *Store) Append(date string, salient bool, text string) (rec.Record, error) {
	var written rec.Record
	err := s.WithLock(func() error {
		var appendErr error
		written, appendErr = s.AppendLocked(date, salient, text)
		return appendErr
	})
	if err != nil {
		return rec.Record{}, err
	}
	return written, nil
}

func (s *Store) AppendLocked(date string, salient bool, text string) (rec.Record, error) {
	if err := s.repair(); err != nil {
		return rec.Record{}, err
	}
	count, err := s.Count()
	if err != nil {
		return rec.Record{}, err
	}

	prev := rec.Genesis
	stamp := date
	if count > 0 {
		last, err := s.Get(count - 1)
		if err != nil {
			return rec.Record{}, fmt.Errorf("reading the newest memory: %w", err)
		}
		prev = last.Hash
		if stamp < last.Date {
			stamp = last.Date
		}
	}

	buf, err := rec.Encode(rec.Record{ID: count, Date: stamp, Salient: salient, Text: text}, prev)
	if err != nil {
		return rec.Record{}, err
	}

	file, err := os.OpenFile(s.LogPath(), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return rec.Record{}, fmt.Errorf("opening %s: %w", s.LogPath(), err)
	}
	if _, err := file.Write(buf); err != nil {
		file.Close()
		return rec.Record{}, fmt.Errorf("appending to %s: %w", s.LogPath(), err)
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return rec.Record{}, fmt.Errorf("syncing %s: %w", s.LogPath(), err)
	}
	if err := file.Close(); err != nil {
		return rec.Record{}, fmt.Errorf("closing %s: %w", s.LogPath(), err)
	}
	return rec.Decode(buf)
}

func (s *Store) repair() error {
	info, err := os.Stat(s.LogPath())
	if err != nil {
		return fmt.Errorf("sizing %s: %w", s.LogPath(), err)
	}
	partial := info.Size() % rec.Len
	if partial == 0 {
		return nil
	}
	if err := os.Truncate(s.LogPath(), info.Size()-partial); err != nil {
		return fmt.Errorf("truncating the partial record of %s: %w", s.LogPath(), err)
	}
	return nil
}

func decodeAll(buf []byte) ([]rec.Record, error) {
	records := make([]rec.Record, 0, len(buf)/rec.Len)
	for offset := 0; offset+rec.Len <= len(buf); offset += rec.Len {
		r, err := rec.Decode(buf[offset : offset+rec.Len])
		if err != nil {
			return nil, err
		}
		records = append(records, r)
	}
	return records, nil
}
