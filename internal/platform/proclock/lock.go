// Package proclock owns the "one PipelineGen per data directory" invariant.
//
// The 2026-12-09 incident had a rogue `pipelinegen` (started outside systemd)
// holding :8000 while systemd crash-looped a second instance every ~12s. Both
// processes claimed jobs and answered /health, so every diagnostic in the
// toolchain agreed with itself and disagreed with reality. A kernel flock taken
// before the HTTP listener and the worker start makes that state impossible:
// the second instance exits immediately, and its error names the PID that owns
// the lock.
package proclock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// ErrAlreadyRunning is returned when another process holds the lock. Callers
// can test it with errors.Is to distinguish "already running" from a real I/O
// failure on the lock file.
var ErrAlreadyRunning = errors.New("another pipelinegen process holds the lock")

// Lock is an exclusively held advisory lock. The file stays on disk after
// Close so the next holder can reuse it; only the flock is released.
type Lock struct {
	file *os.File
	path string
}

// Acquire takes a non-blocking exclusive flock on path.
//
// The lock is advisory but host-wide: it is enforced between every process that
// calls Acquire, including one started by hand outside systemd. A missing parent
// directory is created, because the lock must not fail on a fresh data dir.
func Acquire(path string) (*Lock, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, errors.New("process lock path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create process lock directory: %w", err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open process lock %s: %w", path, err)
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return nil, fmt.Errorf("%w: %s (holder pid %s)", ErrAlreadyRunning, path, readPID(path))
		}
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	// Record the holder for operators. The flock is the authority; the PID is
	// only the explanation attached to a refusal, so a failed write must not
	// fail startup.
	if err := file.Truncate(0); err == nil {
		_, _ = file.WriteAt([]byte(strconv.Itoa(os.Getpid())+"\n"), 0)
		_ = file.Sync()
	}
	return &Lock{file: file, path: path}, nil
}

// Path is the file this lock is held on.
func (l *Lock) Path() string {
	if l == nil {
		return ""
	}
	return l.path
}

// Close releases the lock. It is safe to call on a nil Lock.
func (l *Lock) Close() error {
	if l == nil || l.file == nil {
		return nil
	}
	err := syscall.Flock(int(l.file.Fd()), syscall.LOCK_UN)
	if closeErr := l.file.Close(); err == nil {
		err = closeErr
	}
	l.file = nil
	return err
}

// readPID returns the holder PID recorded in path, or "unknown". It is used
// only to make the refusal actionable; it never decides whether the lock is
// held.
func readPID(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "unknown"
	}
	pid := strings.TrimSpace(string(raw))
	if pid == "" {
		return "unknown"
	}
	return pid
}
