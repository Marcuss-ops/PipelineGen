package main

// gc_workspace_marker.go — a job workspace is live only while its owner is.
//
// Ticket belen-stefano-postmortem/10: a workspace from 2026-12-09 kept the GC
// blocked and the disk reached 97%, because "active" was inferred from mtimes
// and any stray write kept it recent forever. The marker records the owning
// PID and a heartbeat; a dead PID or a heartbeat older than 5 minutes is stale
// even when a file in the tree is newer. A workspace without a marker keeps the
// historical mtime rule, so older runners are not collected mid-run.

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

const (
	workspaceMarkerName      = ".active.json"
	workspaceHeartbeatMaxAge = 5 * time.Minute
)

// workspaceMarker is written by the job runner into its workspace root.
type workspaceMarker struct {
	PID         int    `json:"pid"`
	JobID       string `json:"job_id,omitempty"`
	StartedAt   string `json:"started_at,omitempty"`
	HeartbeatAt string `json:"heartbeat_at,omitempty"`
}

// workspaceMarkerLive answers whether a workspace carries a marker, and if so
// whether its owner is still alive. known=false means no marker exists and the
// caller must use the mtime fallback.
//
// A malformed marker is treated as LIVE: deleting bytes whose owner could not
// be identified is worse than a delayed sweep.
func workspaceMarkerLive(dir string, now time.Time) (live bool, known bool) {
	raw, err := os.ReadFile(filepath.Join(dir, workspaceMarkerName))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, false
		}
		return true, true
	}
	var marker workspaceMarker
	if err := json.Unmarshal(raw, &marker); err != nil {
		return true, true
	}
	if marker.PID <= 0 {
		return true, true
	}
	if !processAlive(marker.PID) {
		return false, true
	}
	heartbeat := marker.HeartbeatAt
	if heartbeat == "" {
		heartbeat = marker.StartedAt
	}
	if heartbeat == "" {
		return true, true
	}
	at, err := time.Parse(time.RFC3339, heartbeat)
	if err != nil {
		at, err = time.Parse(time.RFC3339Nano, heartbeat)
		if err != nil {
			return true, true
		}
	}
	if now.Sub(at) > workspaceHeartbeatMaxAge {
		return false, true
	}
	return true, true
}

// processAlive reports whether pid exists. EPERM means it exists but belongs to
// another user, which is still alive.
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
