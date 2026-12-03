package adapters

// cliprender_plan.go wires the deterministic ASS artifact compiler used by
// clip.render. Rendering itself is owned by the RenderingGen/Chronon executor
// in internal/platform/renderinggen; this package contains no render engine
// adapter.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/texttracks"
	cliprender "github.com/Marcuss-ops/PipelineGen/internal/capabilities/cliprender"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"github.com/Marcuss-ops/PipelineGen/pkg/cacheutil"
)

// ClipRenderSubtitleCompiler implements the capability's SubtitleCompiler
// port with the canonical ASS generator. The artifact is written into the
// run's scratch dir and validated before the plan is sealed.
type ClipRenderSubtitleCompiler struct {
	artifacts detail.SubtitleArtifactRepository
}

// SetArtifactRepository attaches the canonical subtitle-artifact registry.
// A current READY artifact is reused only when its local bytes, hash, style,
// duration and Drive publication are all still valid.
func (c *ClipRenderSubtitleCompiler) SetArtifactRepository(repo detail.SubtitleArtifactRepository) {
	if c != nil {
		c.artifacts = repo
	}
}

// assContentCache reuses deterministic ASS generation across repeated renders
// of the same transcript/style. It is a content cache, not a render cache.
//
// The cache is a bounded LRU (assContentCacheCapacity entries): entries are
// keyed by transcript/style hash and are fully deterministic, so eviction
// only costs a cheap recompile on the next render of the same cues — never
// a semantic change. Bounding replaces the historical unbounded sync.Map +
// full-sweep janitor, which destroyed every warm entry at once every 10
// minutes (guaranteed cold spike) and burned a goroutine + full scan even
// when the map was empty.
const assContentCacheCapacity = 512

var assContentCache = cacheutil.NewLRU(assContentCacheCapacity)

func (c *ClipRenderSubtitleCompiler) Compile(ctx context.Context, in cliprender.SubtitleCompileInput) (*cliprender.SubtitleArtifact, error) {
	switch in.Mode {
	case cliprender.SubtitlesModeBurn, cliprender.SubtitlesModeSidecar:
	default:
		return nil, fmt.Errorf("%w: invalid subtitle mode %q", cliprender.ErrSubtitleCompileUnavailable, in.Mode)
	}
	if len(in.Cues) == 0 {
		return nil, fmt.Errorf("%w: zero cues for asset %q — speech recognition is never regenerated for subtitles", cliprender.ErrSubtitleCompileUnavailable, in.AssetID)
	}
	if c != nil && c.artifacts != nil {
		current, err := c.artifacts.FindCurrent(ctx, in.AssetID, in.Language, detail.SubtitleFormatASS)
		if err != nil {
			return nil, fmt.Errorf("%w: lookup current ASS artifact: %v", cliprender.ErrSubtitleCompileUnavailable, err)
		}
		if current != nil && current.Status == detail.SubtitleStatusReady &&
			current.StyleVersion == in.StyleID && current.LocalPath != "" &&
			current.DriveFileID != "" {
			// A current row is only a cache candidate. If its local bytes have
			// disappeared, its ASS is stale/invalid, or its hash no longer
			// matches, fall through to deterministic regeneration from the
			// canonical cues below. A different style is also a normal cache
			// miss: one asset has one current row, so a new requested style must
			// never turn into a request failure.
			if _, statErr := os.Stat(current.LocalPath); statErr == nil {
				if validateErr := texttracks.ValidateASSFile(current.LocalPath, in.ClipDurationMS); validateErr == nil {
					sha, _, hashErr := digest.SHA256File(current.LocalPath)
					if hashErr == nil && sha == current.ContentSHA256 {
						cliprender.RecordSubtitleCacheFacts(current.LocalPath, cliprender.SubtitleCacheFacts{ContentCacheHit: true, ArtifactCacheHit: true, Measured: true})
						return &cliprender.SubtitleArtifact{LocalPath: current.LocalPath, SHA256: sha, Mode: in.Mode, StyleID: current.StyleVersion, DriveFileID: current.DriveFileID, DriveLink: current.DriveURL}, nil
					}
				}
			}
		}
	}
	cues := trimClipRenderCues(in.Cues, in.ClipDurationMS)
	if len(cues) == 0 {
		return nil, fmt.Errorf("%w: no cues remain inside clip duration for asset %q", cliprender.ErrSubtitleCompileUnavailable, in.AssetID)
	}
	// Canonical transcripts arrive with producer-dependent granularity (VTT
	// chunks of 1-2s, Whisper segments up to 7.5s). Burned captions are
	// normalized to the short-form reading contract BEFORE the ASS is compiled
	// so the artifact and the burned Chronon layers share one cue timeline.
	cues = mapTimedCues(texttracks.NormalizeShortFormCues(mapClipRenderCues(cues), texttracks.DefaultShortFormPolicy()))
	if len(cues) == 0 {
		return nil, fmt.Errorf("%w: no cues remain inside clip duration for asset %q", cliprender.ErrSubtitleCompileUnavailable, in.AssetID)
	}
	canonicalCues := mapClipRenderCues(cues)
	key := digest.SHA256String(fmt.Sprintf("%s\x00%s\x00%v", in.Language, in.StyleID, canonicalCues))
	var content string
	contentCacheHit := false
	if cached, ok := assContentCache.Get(key); ok {
		content = cached.(string)
		contentCacheHit = true
	} else {
		generated, err := texttracks.CompileASSContent(canonicalCues, in.StyleID)
		if err != nil {
			return nil, fmt.Errorf("%w: compile ASS content: %v", cliprender.ErrSubtitleCompileUnavailable, err)
		}
		content = generated
		assContentCache.Put(key, content)
	}
	contentBytes := []byte(content)
	// Validate the bytes BEFORE they reach the filesystem. If the generator
	// ever emits a malformed document, the failure names the section/dialogue
	// problem and the asset, instead of surfacing later as a truncated-file
	// read on one clip.
	if err := texttracks.ValidateASSContent(contentBytes, in.ClipDurationMS); err != nil {
		return nil, fmt.Errorf("%w: invalid ASS content for asset %q before write: %v", cliprender.ErrSubtitleCompileUnavailable, in.AssetID, err)
	}
	if err := os.MkdirAll(in.OutputDir, 0o755); err != nil {
		return nil, fmt.Errorf("create subtitle output dir %q: %w", in.OutputDir, err)
	}
	localPath := filepath.Join(in.OutputDir, "subtitles.ass")
	sha := digest.SHA256String(content)
	artifactCacheHit := false
	if existing, err := os.ReadFile(localPath); err == nil && string(existing) == content {
		if err := texttracks.ValidateASSFile(localPath, in.ClipDurationMS); err == nil {
			cliprender.RecordSubtitleCacheFacts(localPath, cliprender.SubtitleCacheFacts{ContentCacheHit: contentCacheHit, ArtifactCacheHit: true, Measured: true})
			return &cliprender.SubtitleArtifact{LocalPath: localPath, SHA256: sha, Mode: in.Mode, StyleID: in.StyleID}, nil
		}
		// Equal bytes that do not validate can only be a legacy/partial
		// artifact from an older writer. Fall through and replace it with the
		// already-validated content instead of failing the whole clip.
	}
	cacheDir := filepath.Join(filepath.Dir(filepath.Dir(in.OutputDir)), "subtitle-cache")
	cachePath := filepath.Join(cacheDir, sha+".ass")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return nil, fmt.Errorf("create subtitle cache dir %q: %w", cacheDir, err)
	}
	if _, err := os.Stat(cachePath); err == nil {
		artifactCacheHit = true
	} else if os.IsNotExist(err) {
		if err := texttracks.WriteASSArtifact(cachePath, contentBytes); err != nil {
			return nil, fmt.Errorf("write cached ASS artifact %q: %w", cachePath, err)
		}
	} else if err != nil {
		return nil, fmt.Errorf("stat cached ASS artifact %q: %w", cachePath, err)
	}
	// Atomic replace instead of link/copy: a concurrent compile or a retry can
	// no longer expose a reader to a half-written subtitles.ass.
	if err := texttracks.WriteASSArtifact(localPath, contentBytes); err != nil {
		return nil, fmt.Errorf("write ASS artifact %q: %w", localPath, err)
	}
	repaired := false
	if err := texttracks.ValidateASSFile(localPath, in.ClipDurationMS); err != nil {
		repaired, err = texttracks.RepairASSFile(localPath, in.StyleID, in.ClipDurationMS)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid ASS for asset %q at %s: %v", cliprender.ErrSubtitleCompileUnavailable, in.AssetID, localPath, err)
		}
	}
	if repaired {
		// The repair preserves the dialogue/style but can change the bytes;
		// the artifact hash must describe what is on disk.
		if repairedSHA, _, hashErr := digest.SHA256File(localPath); hashErr == nil {
			sha = repairedSHA
		}
	}
	cliprender.RecordSubtitleCacheFacts(localPath, cliprender.SubtitleCacheFacts{ContentCacheHit: contentCacheHit, ArtifactCacheHit: artifactCacheHit, Repaired: repaired, Measured: true})
	return &cliprender.SubtitleArtifact{LocalPath: localPath, SHA256: sha, Mode: in.Mode, StyleID: in.StyleID}, nil
}

func trimClipRenderCues(in []cliprender.Cue, durationMS int64) []cliprender.Cue {
	if durationMS <= 0 {
		return append([]cliprender.Cue(nil), in...)
	}
	out := make([]cliprender.Cue, 0, len(in))
	for _, cue := range in {
		if cue.StartMs >= durationMS {
			continue
		}
		if cue.EndMs > durationMS {
			cue.EndMs = durationMS
		}
		if cue.EndMs > cue.StartMs {
			out = append(out, cue)
		}
	}
	return out
}
