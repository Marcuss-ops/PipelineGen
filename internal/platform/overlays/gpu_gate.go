package overlays

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// GPUGate bounds concurrent GPU ownership on one host. The lock is
// synchronization only; it is not job state or SSOT.
//
// SLOTS. The historical gate was a single exclusive flock, so concurrency was
// pinned to 1 host-wide and no measured >1 experiment was expressible. The gate
// now owns N lock files (one per slot) and admits up to N holders:
//
//	slots == 1 → EXACTLY the historical behaviour: one exclusive flock on the
//	             configured path, host-wide. This is the default, so an
//	             existing single-lock deployment is byte-identical.
//	slots == N → N holders, each on its own flock file, so the mutual exclusion
//	             still holds ACROSS PROCESSES on the same lock path.
//
// Slot 0 is the configured path itself (not a renamed sibling), so a peer
// process that was told RENDERINGGEN_GPU_LOCK=/run/pipelinegen/gpu-0.lock keeps
// contending on the same file. Additional slots are siblings named
// <path>.slot<i>; a peer must be given the same slot count to use them.
type GPUGate struct {
	paths []string
	// slots is the in-process admission semaphore. Its capacity equals the
	// number of lock files, so at most N holders exist in this process and each
	// one holds a distinct file — the flock loop can never deadlock against it.
	slots chan struct{}
}

// DefaultGPUGateSlots is the shipped worker lane count. RenderingGen's
// config.yaml and the systemd drop-in both pin 2: three concurrent GPU sessions
// plus resident Ollama reproduced VK_ERROR_OUT_OF_DEVICE_MEMORY on 2026-11-22.
// Admission must never silently allow one more than the worker can execute.
const DefaultGPUGateSlots = 2

// ValidateGPUSlotParity is the startup assertion that admission cannot exceed
// the worker's real lane count. RenderingGen declares worker.gpu_lanes;
// PipelineGen declares RENDERINGGEN_GPU_SLOTS. They must be the same number.
func ValidateGPUSlotParity(workerLanes, admissionSlots int) error {
	if workerLanes < 1 || admissionSlots < 1 {
		return fmt.Errorf("GPU slot parity: worker lanes and admission slots must be >= 1 (lanes=%d, slots=%d)", workerLanes, admissionSlots)
	}
	if workerLanes != admissionSlots {
		return fmt.Errorf("GPU slot parity: worker.gpu_lanes=%d but RENDERINGGEN_GPU_SLOTS=%d; set both to the same value", workerLanes, admissionSlots)
	}
	return nil
}

// ResolveGPUGateSlots parses the shared RenderingGen GPU slot declaration.
// Invalid or absent values use the same conservative repository default in
// PipelineGen and RenderingGen.
func ResolveGPUGateSlots(raw string) (slots int, explicit bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return DefaultGPUGateSlots, false
	}
	n, err := strconv.Atoi(trimmed)
	if err != nil || n < 1 {
		return DefaultGPUGateSlots, false
	}
	return n, true
}

// ConfiguredGPUGateConfig returns the one host-wide lock path and slot count
// consumed by both the RenderingGen worker and PipelineGen's local map renderer.
func ConfiguredGPUGateConfig() (path string, slots int) {
	path = strings.TrimSpace(os.Getenv("RENDERINGGEN_GPU_LOCK"))
	if path == "" {
		path = filepath.Join(os.TempDir(), "pipelinegen", "gpu-0.lock")
	}
	slots, _ = ResolveGPUGateSlots(os.Getenv("RENDERINGGEN_GPU_SLOTS"))
	return path, slots
}

// ValidateGPUParityWithSockets is the complete VS-08 startup rule: the
// admission slots must match the worker lanes AND the worker must have at
// least as many healthy Chronon render sockets as lanes. A host with six
// healthy daemons but gpu_lanes=1 is NOT evidence that six lanes are safe;
// conversely three declared lanes with one socket is over-admission.
func ValidateGPUParityWithSockets(workerLanes, admissionSlots, healthySockets int) error {
	if err := ValidateGPUSlotParity(workerLanes, admissionSlots); err != nil {
		return err
	}
	if healthySockets < workerLanes {
		return fmt.Errorf("GPU socket parity: worker.gpu_lanes=%d but only %d healthy Chronon sockets; add sockets to chronon.socket_paths or lower gpu_lanes", workerLanes, healthySockets)
	}
	return nil
}

// NewConfiguredGPUGate builds a gate using the shared host-wide environment
// contract, returning the resolved values for diagnostics and tests.
func NewConfiguredGPUGate() (*GPUGate, string, int, error) {
	path, slots := ConfiguredGPUGateConfig()
	gate, err := NewGPUGateWithSlots(path, slots)
	return gate, path, slots, err
}

// NewGPUGate preserves the historical single-slot constructor.
func NewGPUGate(path string) (*GPUGate, error) {
	return NewGPUGateWithSlots(path, 1)
}

// NewGPUGateWithSlots constructs a gate admitting up to `slots` concurrent
// holders. A non-positive slot count falls back to the serialized default.
func NewGPUGateWithSlots(path string, slots int) (*GPUGate, error) {
	if path == "" {
		return nil, fmt.Errorf("gpu gate path is empty")
	}
	if slots < 1 {
		slots = 1
	}
	g := &GPUGate{
		paths: make([]string, slots),
		slots: make(chan struct{}, slots),
	}
	for i := range g.paths {
		p := path
		if i > 0 {
			p = fmt.Sprintf("%s.slot%d", path, i)
		}
		if err := os.MkdirAll(filepathDir(p), 0755); err != nil {
			return nil, err
		}
		g.paths[i] = p
	}
	return g, nil
}

func (g *GPUGate) Acquire(ctx context.Context) (func(), error) {
	if g == nil {
		return nil, fmt.Errorf("gpu gate is nil")
	}
	// In-process admission, then the cross-process flock. The semaphore is
	// acquired first so a waiting caller costs no file descriptor.
	select {
	case g.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	releaseSlot := func() { <-g.slots }

	f, err := g.acquireFile(ctx)
	if err != nil {
		releaseSlot()
		return nil, err
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
			_ = f.Close()
			releaseSlot()
		})
	}, nil
}

// acquireFile takes an exclusive, non-blocking flock on the first free slot
// file, retrying with a short backoff until the context is done. Every slot is
// tried on each pass, so a holder released by ANOTHER PROCESS is picked up by
// this process without waiting for an in-process holder to finish.
func (g *GPUGate) acquireFile(ctx context.Context) (*os.File, error) {
	for {
		for _, path := range g.paths {
			f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0644)
			if err != nil {
				return nil, err
			}
			err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
			if err == nil {
				return f, nil
			}
			_ = f.Close()
			if err != syscall.EWOULDBLOCK && err != syscall.EAGAIN {
				return nil, err
			}
		}
		t := time.NewTimer(25 * time.Millisecond)
		select {
		case <-ctx.Done():
			if !t.Stop() {
				<-t.C
			}
			return nil, ctx.Err()
		case <-t.C:
		}
	}
}

func filepathDir(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' {
			if i == 0 {
				return "/"
			}
			return path[:i]
		}
	}
	return "."
}
