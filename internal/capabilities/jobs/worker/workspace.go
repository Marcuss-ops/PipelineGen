package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type Workspace struct {
	Root string
}

func NewWorkspace(root string) (*Workspace, error) {
	if root == "" {
		return nil, fmt.Errorf("worker workspace: configured persistent root is required")
	}
	if err := os.MkdirAll(root, 0755); err != nil {
		return nil, err
	}
	return &Workspace{Root: root}, nil
}

func (w *Workspace) JobDir(jobID string) string {
	return filepath.Join(w.Root, "jobs", jobID)
}

func (w *Workspace) Prepare(jobID string) (string, error) {
	if jobID == "" {
		return "", fmt.Errorf("job_id required")
	}
	base := w.JobDir(jobID)
	for _, sub := range []string{"input", "work", "output"} {
		if err := os.MkdirAll(filepath.Join(base, sub), 0755); err != nil {
			return "", err
		}
	}
	// The marker is what lets the GC distinguish a live long run from a
	// crashed workspace that keeps a recent mtime (ticket
	// belen-stefano-postmortem/10).
	if err := writeWorkspaceMarker(base, jobID, time.Now().UTC()); err != nil {
		return "", err
	}
	return base, nil
}

// StartHeartbeat refreshes the workspace marker until the returned stop
// function is called or ctx ends. A missed beat older than 5 minutes marks the
// workspace stale for the GC.
func (w *Workspace) StartHeartbeat(ctx context.Context, jobID string) (stop func()) {
	base := w.JobDir(jobID)
	ticker := time.NewTicker(30 * time.Second)
	done := make(chan struct{})
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-done:
				return
			case now := <-ticker.C:
				_ = writeWorkspaceMarker(base, jobID, now.UTC())
			}
		}
	}()
	return func() {
		close(done)
	}
}

// workspaceMarkerPayload mirrors cmd/velox's reader. It is duplicated on
// purpose: the worker cannot import a CLI main package.
func writeWorkspaceMarker(dir, jobID string, now time.Time) error {
	if dir == "" {
		return nil
	}
	payload := map[string]any{
		"pid":          os.Getpid(),
		"job_id":       jobID,
		"started_at":   now.Format(time.RFC3339),
		"heartbeat_at": now.Format(time.RFC3339),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, ".active.json.tmp")
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, ".active.json"))
}

func (w *Workspace) Cleanup(jobID string) error {
	if jobID == "" {
		return nil
	}
	return os.RemoveAll(w.JobDir(jobID))
}
