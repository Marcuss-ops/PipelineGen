package script

// remote_final_job_stock_snapshot.go — the durable side of the t=0 stock
// inventory. The prewarm resolves the whole selection once and seeds the
// handoff cache; this file keeps that snapshot under the configured persistent
// temp root, so a restarted Producer still hands FINALIZE the exact same
// (drive_file_id, sha256, size_bytes) without querying the catalog again.
//
// It is deliberately a run-scoped cache, not a second source of truth: a load
// failure or a stale file is a miss, and the per-asset resolver recomputes the
// identity fail-closed.

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

type stockSnapshotDocument struct {
	RunID  string                    `json:"run_id"`
	Assets map[string]map[string]any `json:"assets"`
}

func (a *RemoteFinalJobAdapter) stockSnapshotPath(runID string) string {
	if a == nil {
		return ""
	}
	root := strings.TrimSpace(a.tempRoot)
	runID = strings.TrimSpace(runID)
	if root == "" || runID == "" {
		return ""
	}
	return filepath.Join(root, "stock-snapshots", digest.SHA256String(runID)+".json")
}

// persistStockSnapshot writes the seeded references atomically. The copy is
// taken under the cache mutex; the file I/O happens outside it.
func (a *RemoteFinalJobAdapter) persistStockSnapshot(runID string) {
	path := a.stockSnapshotPath(runID)
	if path == "" {
		return
	}
	a.resolvedMu.Lock()
	assets := make(map[string]map[string]any, len(a.resolved))
	for key, ref := range a.resolved {
		if !strings.HasPrefix(key, "drive:") {
			continue
		}
		assets[key] = copyFinalJobRef(ref)
	}
	a.resolvedMu.Unlock()
	if len(assets) == 0 {
		return
	}
	raw, err := json.Marshal(stockSnapshotDocument{RunID: strings.TrimSpace(runID), Assets: assets})
	if err != nil {
		log.Printf("stock snapshot encode run_id=%s: %v", runID, err)
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		log.Printf("stock snapshot mkdir run_id=%s: %v", runID, err)
		return
	}
	temp := path + ".tmp"
	if err := os.WriteFile(temp, raw, 0o644); err != nil {
		log.Printf("stock snapshot write run_id=%s: %v", runID, err)
		return
	}
	if err := os.Rename(temp, path); err != nil {
		log.Printf("stock snapshot rename run_id=%s: %v", runID, err)
	}
}

// loadStockSnapshot restores the references for ONE run. It only installs the
// document when the cache is still empty and still scoped to the same run, so
// a concurrent warm cannot be overwritten by an older file.
func (a *RemoteFinalJobAdapter) loadStockSnapshot(runID string) {
	path := a.stockSnapshotPath(runID)
	if path == "" {
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var document stockSnapshotDocument
	if err := json.Unmarshal(raw, &document); err != nil {
		log.Printf("stock snapshot decode run_id=%s: %v", runID, err)
		return
	}
	if strings.TrimSpace(document.RunID) != strings.TrimSpace(runID) || len(document.Assets) == 0 {
		return
	}
	a.resolvedMu.Lock()
	defer a.resolvedMu.Unlock()
	if a.resolvedRunID != strings.TrimSpace(runID) || a.resolved != nil {
		return
	}
	a.resolved = make(map[string]map[string]any, len(document.Assets))
	for key, ref := range document.Assets {
		if ref == nil {
			continue
		}
		a.resolved[key] = normalizeStockSnapshotRef(ref)
	}
}

// normalizeStockSnapshotRef restores the integer fields JSON decoded as
// float64. The handoff contract carries size/duration as integers.
func normalizeStockSnapshotRef(ref map[string]any) map[string]any {
	out := copyFinalJobRef(ref)
	for _, key := range []string{"size_bytes", "duration_us", "duration_ms"} {
		if value, ok := out[key].(float64); ok {
			out[key] = int64(value)
		}
	}
	return out
}
