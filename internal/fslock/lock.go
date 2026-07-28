//go:build unix

package fslock

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

const Name = "LOCK"

type Lock struct {
	file *os.File
}

func Acquire(dir string) (*Lock, error) {
	path := filepath.Join(dir, Name)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", path, err)
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX); err != nil {
		file.Close()

		return nil, fmt.Errorf("locking %s: %w", path, err)
	}

	return &Lock{file: file}, nil
}

func (l *Lock) Release() error {
	unlockErr := syscall.Flock(int(l.file.Fd()), syscall.LOCK_UN)
	closeErr := l.file.Close()
	if unlockErr != nil {
		return fmt.Errorf("unlocking %s: %w", l.file.Name(), unlockErr)
	}
	if closeErr != nil {
		return fmt.Errorf("closing %s: %w", l.file.Name(), closeErr)
	}

	return nil
}
