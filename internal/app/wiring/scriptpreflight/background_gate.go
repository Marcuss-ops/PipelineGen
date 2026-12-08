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

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaregistry"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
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
}

// NewBackgroundAvailabilityGate builds the gate. casDir is the root of
// cas/sha256; mediaDirs are optional legacy local roots (for example
// data/media/backgrounds).
func NewBackgroundAvailabilityGate(reader BackgroundDriveReader, casDir string, mediaDirs ...string) *BackgroundAvailabilityGate {
	return &BackgroundAvailabilityGate{reader: reader, casDir: strings.TrimSpace(casDir), mediaDirs: mediaDirs}
}

// BackgroundAvailable implements the script preflight port.
func (g *BackgroundAvailabilityGate) BackgroundAvailable(ctx context.Context, assetID string) (bool, string, error) {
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
