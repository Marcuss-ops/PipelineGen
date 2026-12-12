package scriptpreflight

// Background plate availability gate (ticket 09, 2026-12-08).
//
// The editorial policy used to select drive-background-04 and the render found
// out at COMPILING_AUDIO, after TTS, that Drive answered 404. This gate answers
// the same question before the job starts: are the certified bytes in CAS, or
// is the Drive identity still reachable and a video? It never downloads the
// plate; a missing local copy is not fatal when Drive metadata is healthy.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaregistry"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
)

const (
	defaultAvailableTTL   = 10 * time.Minute
	defaultUnavailableTTL = time.Minute
)

// BackgroundDriveReader is the narrow Drive metadata surface the gate needs.
type BackgroundDriveReader interface {
	GetFileMeta(ctx context.Context, fileID string) (*drive.FileMeta, error)
}

// BackgroundAvailabilityGate resolves a plate alias through the catalog and
// checks CAS bytes or Drive metadata.
type BackgroundAvailabilityGate struct {
	reader    BackgroundDriveReader
	casDir    string
	mediaDirs []string

	// Availability is memoized per plate: one payload can carry many items and
	// every item asks the same question. An available verdict is cached longer
	// than a refusal, so a transient Drive error cannot keep a plate blocked
	// for the whole TTL.
	mu      sync.Mutex
	cache   map[string]availabilityEntry
	okTTL   time.Duration
	failTTL time.Duration
}

type availabilityEntry struct {
	available bool
	reason    string
	err       error
	expires   time.Time
}

// NewBackgroundAvailabilityGate builds the gate. casDir is the root of
// cas/sha256; mediaDirs are optional legacy local roots (for example
// data/media/backgrounds).
func NewBackgroundAvailabilityGate(reader BackgroundDriveReader, casDir string, mediaDirs ...string) *BackgroundAvailabilityGate {
	return &BackgroundAvailabilityGate{
		reader:    reader,
		casDir:    strings.TrimSpace(casDir),
		mediaDirs: mediaDirs,
		cache:     make(map[string]availabilityEntry),
		okTTL:     defaultAvailableTTL,
		failTTL:   defaultUnavailableTTL,
	}
}

// WithCacheTTL overrides the memoization windows. A non-positive value keeps
// the default. Tests use a zero window to observe every probe.
func (g *BackgroundAvailabilityGate) WithCacheTTL(available, unavailable time.Duration) *BackgroundAvailabilityGate {
	if g == nil {
		return g
	}
	if available > 0 {
		g.okTTL = available
	}
	if unavailable > 0 {
		g.failTTL = unavailable
	}
	return g
}

// AvailableFunc adapts the gate to mediaregistry's availability predicate so
// policy selection and preflight ask the same question.
func (g *BackgroundAvailabilityGate) AvailableFunc() func(string) bool {
	if g == nil {
		return nil
	}
	return func(assetID string) bool {
		ok, _, _ := g.BackgroundAvailable(context.Background(), assetID)
		return ok
	}
}

// Invalidate drops a memoized verdict. force_refresh uses it so a repaired
// asset becomes selectable on the next submit.
func (g *BackgroundAvailabilityGate) Invalidate(assetID string) {
	if g == nil {
		return
	}
	g.mu.Lock()
	delete(g.cache, assetID)
	g.mu.Unlock()
}

// BackgroundAvailable implements the script preflight port.
func (g *BackgroundAvailabilityGate) BackgroundAvailable(ctx context.Context, assetID string) (bool, string, error) {
	if g == nil {
		return false, "gate non collegato", nil
	}
	if entry, ok := g.cached(assetID); ok {
		return entry.available, entry.reason, entry.err
	}
	available, reason, err := g.probe(ctx, assetID)
	g.store(assetID, available, reason, err)
	return available, reason, err
}

func (g *BackgroundAvailabilityGate) cached(assetID string) (availabilityEntry, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	entry, ok := g.cache[assetID]
	if !ok {
		return availabilityEntry{}, false
	}
	if time.Now().After(entry.expires) {
		delete(g.cache, assetID)
		return availabilityEntry{}, false
	}
	return entry, true
}

func (g *BackgroundAvailabilityGate) store(assetID string, available bool, reason string, err error) {
	ttl := g.failTTL
	if available {
		ttl = g.okTTL
	}
	if ttl <= 0 {
		return
	}
	g.mu.Lock()
	if g.cache == nil {
		g.cache = make(map[string]availabilityEntry)
	}
	g.cache[assetID] = availabilityEntry{available: available, reason: reason, err: err, expires: time.Now().Add(ttl)}
	g.mu.Unlock()
}

// probe answers the single question: are the certified bytes reachable from
// CAS or from one of the configured plate roots, and otherwise is the Drive
// identity still a live video?
func (g *BackgroundAvailabilityGate) probe(ctx context.Context, assetID string) (bool, string, error) {
	asset, ok := mediaregistry.LookupEditorialBackground(assetID)
	if !ok {
		return false, fmt.Sprintf("%q non è un plate editoriale", assetID), nil
	}
	if path, ok := g.localCopy(asset); ok {
		computed, _, err := digest.SHA256File(path)
		if err == nil && strings.EqualFold(computed, asset.SHA256) {
			return true, "", nil
		}
		// A local file with the wrong bytes is not a usable copy; fall through
		// to Drive rather than declaring the plate healthy by name.
	}
	if g.reader == nil {
		return false, "nessuna copia locale certificata e lettore Drive non collegato", nil
	}
	meta, err := g.reader.GetFileMeta(ctx, asset.DriveFileID)
	if err != nil {
		return false, fmt.Sprintf("Drive metadata: %v", err), nil
	}
	if meta == nil || meta.Trashed {
		return false, "file Drive mancante o nel cestino", nil
	}
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(meta.MimeType)), "video/") {
		return false, fmt.Sprintf("mime_type %q non è video", meta.MimeType), nil
	}
	return true, "", nil
}

func (g *BackgroundAvailabilityGate) localCopy(asset mediaregistry.EditorialBackgroundAsset) (string, bool) {
	if g.casDir != "" {
		path := filepath.Join(g.casDir, asset.SHA256[:2], asset.SHA256+".mp4")
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path, true
		}
	}
	for _, dir := range g.mediaDirs {
		if strings.TrimSpace(dir) == "" {
			continue
		}
		path := filepath.Join(dir, asset.Filename)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path, true
		}
	}
	return "", false
}
