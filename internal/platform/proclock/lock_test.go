package proclock

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// TestAcquireIsExclusive is the split-brain regression: the second process must
// be refused while the first holds the lock, and must succeed once it exits.
func TestAcquireIsExclusive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "pipelinegen.lock")

	first, err := Acquire(path)
	if err != nil {
		t.Fatalf("first Acquire: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read lock file: %v", err)
	}
	if got := strings.TrimSpace(string(raw)); got != strconv.Itoa(os.Getpid()) {
		t.Fatalf("lock file holder = %q, want %d", got, os.Getpid())
	}

	second, err := Acquire(path)
	if err == nil {
		_ = second.Close()
		_ = first.Close()
		t.Fatal("second Acquire succeeded while the first lock was held")
	}
	if !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("second Acquire error = %v, want ErrAlreadyRunning", err)
	}

	if err := first.Close(); err != nil {
		t.Fatalf("release first: %v", err)
	}
	third, err := Acquire(path)
	if err != nil {
		t.Fatalf("Acquire after release: %v", err)
	}
	if err := third.Close(); err != nil {
		t.Fatalf("release third: %v", err)
	}
}

// TestConcurrentAcquireHasOneWinner exercises the real race: many goroutines
// attempt the lock and exactly one must win.
func TestConcurrentAcquireHasOneWinner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pipelinegen.lock")

	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		locks []*Lock
		held  int
	)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			lock, err := Acquire(path)
			if err != nil {
				if !errors.Is(err, ErrAlreadyRunning) {
					t.Errorf("Acquire: %v", err)
				}
				return
			}
			mu.Lock()
			locks = append(locks, lock)
			held++
			mu.Unlock()
		}()
	}
	wg.Wait()

	if held != 1 {
		t.Fatalf("holders = %d, want exactly 1", held)
	}
	for _, lock := range locks {
		if err := lock.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
	}
}

func TestAcquireRejectsEmptyPath(t *testing.T) {
	if _, err := Acquire("  "); err == nil {
		t.Fatal("Acquire accepted an empty path")
	}
}
