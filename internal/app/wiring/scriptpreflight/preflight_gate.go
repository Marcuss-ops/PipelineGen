package scriptpreflight

// script_preflight_gate.go adapts the operator inventory read model (the same
// projection GET /api/assets/operator/assets/:id serves) to the narrow port the
// script capability's POST /api/script/preflight consumes.
//
// Why an adapter instead of passing the reader through: the script capability
// must not import another capability's DTO (assets/operator). The adapter owns
// the one translation, so the preflight and the operator console can never read
// different facts about the same asset — both go through AssetInventoryReader.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/operator"
	scriptapi "github.com/Marcuss-ops/PipelineGen/internal/capabilities/script"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/framegate"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
	"github.com/Marcuss-ops/PipelineGen/pkg/urlutil"
)

// scriptAssetPreflightGate projects operator.AssetInspection onto the facts the
// preflight needs.
type scriptAssetPreflightGate struct {
	reader operator.AssetInventoryReader
	mu     sync.Mutex
	local  map[localProbeIdentity]localProbeResult
}

type localProbeIdentity struct {
	path    string
	size    int64
	mtimeNS int64
}

type localProbeResult struct {
	sha256 string
	facts  assemblyready.VideoFacts
}

// NewScriptAssetPreflightGate returns nil when the read model is unavailable, so
// the caller can leave the port unwired (the route then reports
// unverified=true instead of pretending the catalog is clean).
func NewScriptAssetPreflightGate(reader operator.AssetInventoryReader) scriptapi.AssetPreflightReader {
	if reader == nil {
		return nil
	}
	return &scriptAssetPreflightGate{reader: reader, local: make(map[localProbeIdentity]localProbeResult)}
}

func (g *scriptAssetPreflightGate) PreflightAssetFacts(ctx context.Context, clipID string) (scriptapi.AssetPreflightFact, bool, error) {
	inspection, err := g.reader.Get(ctx, clipID)
	if err != nil {
		return scriptapi.AssetPreflightFact{}, false, err
	}
	if inspection == nil {
		return scriptapi.AssetPreflightFact{}, false, nil
	}
	localPath, driveLink, objectStoreSHA256 := resolveInspectionLocations(inspection)
	if localPath == "" {
		localPath = metadataString(inspection.Metadata, "local_path")
	}
	// The canonical column is the last identity fallback: a legacy
	// asset_locations drive row can exist with no web_view_link/external_id,
	// while media_assets.drive_file_id still names the file. Reading it here is
	// what turns a stale "no drive_link" warning into a resolved location.
	if driveLink == "" {
		driveLink = urlutil.DriveFileURL(strings.TrimSpace(inspection.DriveFileID))
	}
	if driveLink == "" {
		driveLink = metadataString(inspection.Metadata, "drive_link")
		if driveLink == "" {
			driveLink = urlutil.DriveFileURL(metadataString(inspection.Metadata, "drive_file_id"))
		}
	}
	var videoReady *bool
	var videoProblems []string
	if strings.EqualFold(strings.TrimSpace(inspection.MediaType), "video") {
		facts, measured := assemblyready.FromMetadata(func(key string) string {
			if value, ok := inspection.Metadata[key].(string); ok {
				return value
			}
			return ""
		})
		if measured {
			ready := facts.AssemblyReady()
			videoReady = &ready
			videoProblems = facts.Deficiencies()
		}
	}
	fact := scriptapi.AssetPreflightFact{
		ClipID:           inspection.ID,
		MediaType:        inspection.MediaType,
		LifecycleState:   string(inspection.LifecycleState),
		AssetState:       string(inspection.AssetState),
		DurationMS:       inspection.DurationMS,
		StreamDurationMS: metadataInt64(inspection.Metadata, "video_stream_duration_ms"),
		FrameCount:       metadataInt64(inspection.Metadata, assemblyready.MetaVideoFrameCount),
		FPSNum:           fpsPart(metadataString(inspection.Metadata, assemblyready.MetaVideoFPS), 0),
		FPSDen:           fpsPart(metadataString(inspection.Metadata, assemblyready.MetaVideoFPS), 1),
		ContentSHA256:    asset.ResolveContentAddress(inspection.ContentHash, inspection.IndexedContentHash),
		TextTracks:       len(inspection.TextTracks),
		// The 360-degree inspection carries both the location projection
		// (has_local_file / has_drive_file, derived from the same CTE the
		// operator list uses) and the raw metadata (local_path / drive_link).
		// Reading both here is what lets the preflight separate "media
		// assente" from "drive link assente" instead of collapsing them.
		HasLocalFile:       inspection.HasLocalFile,
		HasDriveFile:       inspection.HasDriveFile,
		HasObjectStore:     objectStoreSHA256 != "",
		ObjectStoreSHA256:  objectStoreSHA256,
		LocalPath:          localPath,
		DriveLink:          driveLink,
		VideoAssemblyReady: videoReady,
		VideoProblems:      videoProblems,
	}
	if localPath != "" && strings.EqualFold(strings.TrimSpace(inspection.MediaType), "video") {
		physical, probeErr := g.probeLocalVideo(ctx, localPath)
		if probeErr != nil {
			// A catalog can retain a local location after cache cleanup while the
			// same certified bytes remain on Drive. Treat only a missing local
			// path as a remote-only asset; malformed or unreadable local bytes
			// still fail certification. The renderer will materialize and verify
			// the Drive copy before it uses it.
			if os.IsNotExist(probeErr) && inspection.HasDriveFile && driveLink != "" {
				return fact, true, nil
			}
			return fact, true, fmt.Errorf("local media certificate for %s: %w", clipID, probeErr)
		}
		fact.LocalFileSHA256 = physical.sha256
		fact.StreamDurationMS = physical.facts.StreamDuration.Milliseconds()
		fact.FrameCount = physical.facts.FrameCount
		fact.FPSNum, fact.FPSDen = int64(physical.facts.FPSNum), int64(physical.facts.FPSDen)
		ready := physical.facts.AssemblyReady()
		fact.VideoAssemblyReady = &ready
		fact.VideoProblems = physical.facts.Deficiencies()
	}
	return fact, true, nil
}

func (g *scriptAssetPreflightGate) probeLocalVideo(ctx context.Context, path string) (localProbeResult, error) {
	info, err := os.Stat(path)
	if err != nil {
		return localProbeResult{}, err
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 {
		return localProbeResult{}, fmt.Errorf("not a non-empty regular file")
	}
	identity := localProbeIdentity{path: path, size: info.Size(), mtimeNS: info.ModTime().UnixNano()}
	g.mu.Lock()
	if cached, ok := g.local[identity]; ok {
		g.mu.Unlock()
		return cached, nil
	}
	g.mu.Unlock()

	sha, size, err := digest.SHA256File(path)
	if err != nil {
		return localProbeResult{}, err
	}
	if size != identity.size {
		return localProbeResult{}, fmt.Errorf("file changed while hashing: stat=%d bytes hash=%d bytes", identity.size, size)
	}
	facts, err := assemblyready.ProbeVideo(ctx, assemblyready.FFprobePath(""), path)
	if err != nil {
		return localProbeResult{}, err
	}
	current, err := os.Stat(path)
	if err != nil {
		return localProbeResult{}, err
	}
	if current.Size() != identity.size || current.ModTime().UnixNano() != identity.mtimeNS {
		return localProbeResult{}, fmt.Errorf("file changed while probing; certificate discarded")
	}
	result := localProbeResult{sha256: strings.ToLower(strings.TrimSpace(sha)), facts: facts}
	g.mu.Lock()
	if len(g.local) >= 4096 {
		g.local = make(map[localProbeIdentity]localProbeResult)
	}
	g.local[identity] = result
	g.mu.Unlock()
	return result, nil
}

// FrameCertificate rereads the current catalog row for Gate2. No cached Gate1
// facts or duration-derived frame estimates are accepted here.
func (g *scriptAssetPreflightGate) FrameCertificate(ctx context.Context, clipID string) (framegate.MediaCertificate, bool, error) {
	fact, found, err := g.PreflightAssetFacts(ctx, clipID)
	if err != nil || !found {
		return framegate.MediaCertificate{}, found, err
	}
	if !strings.EqualFold(strings.TrimSpace(fact.MediaType), "video") {
		return framegate.MediaCertificate{}, false, nil
	}
	return framegate.MediaCertificate{AssetID: fact.ClipID, SHA256: fact.ContentSHA256,
		FPS: framegate.FPS{Num: fact.FPSNum, Den: fact.FPSDen}, FrameCount: fact.FrameCount, DurationMS: fact.StreamDurationMS}, true, nil
}

func fpsPart(raw string, part int) int64 {
	pieces := strings.Split(strings.TrimSpace(raw), "/")
	if len(pieces) != 2 || part < 0 || part > 1 {
		return 0
	}
	value, _ := strconv.ParseInt(strings.TrimSpace(pieces[part]), 10, 64)
	return value
}

func resolveInspectionLocations(inspection *operator.AssetInspection) (localPath, driveLink, objectStoreSHA256 string) {
	if inspection == nil {
		return "", "", ""
	}
	for _, location := range inspection.Locations {
		if location == nil {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(string(location.LocationKind))) {
		case "local":
			if localPath == "" {
				localPath = strings.TrimPrefix(strings.TrimSpace(location.URI), "file://")
			}
		case "drive":
			if driveLink == "" {
				driveLink = strings.TrimSpace(location.AccessURL)
			}
			if driveLink == "" {
				driveLink = urlutil.DriveFileURL(strings.TrimSpace(location.ExternalID))
			}
			if driveLink == "" {
				uri := strings.TrimSpace(location.URI)
				if strings.HasPrefix(strings.ToLower(uri), "drive://") {
					driveLink = urlutil.DriveFileURL(strings.TrimPrefix(uri, "drive://"))
				} else if uri != "" && !strings.Contains(uri, "://") {
					// A bare id in uri is still a Drive identity, not a link.
					driveLink = urlutil.DriveFileURL(uri)
				} else if uri != "" {
					driveLink = uri
				}
			}
			if driveLink == "" {
				// A download URL is a usable location even when no viewer link
				// was recorded for this legacy row.
				driveLink = strings.TrimSpace(location.DownloadURL)
			}
		case "object_storage", "objectstore", "object-storage":
			if objectStoreSHA256 == "" {
				objectStoreSHA256 = strings.TrimSpace(location.ContentSHA256)
				if objectStoreSHA256 == "" {
					objectStoreSHA256 = strings.TrimSpace(location.ExternalID)
				}
			}
		}
	}
	return localPath, driveLink, objectStoreSHA256
}

// metadataString reads one string entry from the raw metadata_json map. The
// projection is untyped by design (asset.SetMetadataString writes strings), so
// this is the only coercion the gate needs.
func metadataInt64(metadata map[string]any, key string) int64 {
	if len(metadata) == 0 {
		return 0
	}
	switch value := metadata[key].(type) {
	case string:
		if parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64); err == nil {
			return parsed
		}
	case float64:
		return int64(value)
	case int64:
		return value
	case int:
		return int64(value)
	case json.Number:
		if parsed, err := value.Int64(); err == nil {
			return parsed
		}
	}
	return 0
}

func metadataString(metadata map[string]any, key string) string {
	if len(metadata) == 0 {
		return ""
	}
	value, ok := metadata[key]
	if !ok {
		return ""
	}
	text, _ := value.(string)
	return strings.TrimSpace(text)
}
