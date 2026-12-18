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
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/texttracks"
	cliprender "github.com/Marcuss-ops/PipelineGen/internal/capabilities/cliprender"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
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
	// Normalize and identify BEFORE reading the durable registry. The registry
	// lookup used to run first, so a row carrying an ASS compiled from an
	// earlier transcript could be served while its CuesHash was never
	// compared (stale subtitles with a "valid" file hash).
	cues := trimClipRenderCues(in.Cues, in.ClipDurationMS)
	if len(cues) == 0 {
		return nil, fmt.Errorf("%w: no cues remain inside clip duration for asset %q", cliprender.ErrSubtitleCompileUnavailable, in.AssetID)
	}
	// Canonical transcripts arrive with producer-dependent granularity (VTT
	// chunks of 1-2s, Whisper segments up to 7.5s). Burned captions are
	// normalized to the short-form reading contract BEFORE the ASS is compiled
	// so the artifact and the burned Chronon layers share one cue timeline.
	// The contract is measured in REAL font pixels inside the canvas safe-area
	// box: a fixed character count overflowed on wide faces and produced
	// four-line walls.
	canvas := texttracks.SubtitleCanvas{Width: in.CanvasWidth, Height: in.CanvasHeight}
	if canvas.Width <= 0 || canvas.Height <= 0 {
		canvas = texttracks.DefaultSubtitleCanvas()
	}
	layout := cliprenderSubtitleLayout(in.StyleID, in.Style, canvas)
	policy := layout.Policy()
	cues = mapTimedCues(texttracks.NormalizeShortFormCues(mapClipRenderCues(cues), policy))
	if len(cues) == 0 {
		return nil, fmt.Errorf("%w: no cues remain inside clip duration for asset %q", cliprender.ErrSubtitleCompileUnavailable, in.AssetID)
	}
	canonicalCues := mapClipRenderCues(cues)
	identity := texttracks.ComputeSubtitleArtifactIdentity(in.Language, in.StyleID, canonicalCues, canvas, in.Style)

	// The DB current-row fast path is only trustworthy when the request has no
	// explicit visual style: the row is keyed by StyleVersion (the preset id),
	// and a catalog override can change color/outline/plate while keeping the
	// id. A styled request takes the deterministic compile path below, whose
	// cache key includes the style digest.
	if c != nil && c.artifacts != nil && in.Style == nil {
		current, err := c.artifacts.FindCurrent(ctx, in.AssetID, in.Language, detail.SubtitleFormatASS)
		if err != nil {
			return nil, fmt.Errorf("%w: lookup current ASS artifact: %v", cliprender.ErrSubtitleCompileUnavailable, err)
		}
		// A current row is only a cache candidate when it describes THESE cues.
		// The historical row was reused on style + file hash alone, which is
		// exactly how an ASS compiled before a transcript correction survived.
		// An empty CuesHash is a legacy row: one safe miss, then it is rebuilt
		// with a comparable identity by the materializer.
		if current != nil && current.Status == detail.SubtitleStatusReady &&
			current.StyleVersion == in.StyleID && current.CuesHash != "" &&
			current.CuesHash == identity.CuesHash &&
			current.GeneratorVersion == identity.CompilerVersion &&
			current.LocalPath != "" && current.DriveFileID != "" {
			// One read: validate and hash the same buffer (no TOCTOU between
			// ValidateASSFile and SHA256File, no second disk read).
			if _, sha, readErr := texttracks.ReadValidateAndHashASS(current.LocalPath, in.ClipDurationMS); readErr == nil && sha == current.ContentSHA256 {
				cliprender.RecordSubtitleCacheFacts(current.LocalPath, cliprender.SubtitleCacheFacts{ContentCacheHit: true, ArtifactCacheHit: true, Measured: true})
				return &cliprender.SubtitleArtifact{LocalPath: current.LocalPath, SHA256: sha, Mode: in.Mode, StyleID: current.StyleVersion, DriveFileID: current.DriveFileID, DriveLink: current.DriveURL}, nil
			}
		}
	}
	// One identity for the RAM LRU, the on-disk cache and the durable row.
	key := identity.ArtifactKey
	var content string
	contentCacheHit := false
	if cached, ok := assContentCache.Get(key); ok {
		content = cached.(string)
		contentCacheHit = true
	} else {
		generated, err := texttracks.CompileASSContentWithStyleAndCanvas(canonicalCues, in.StyleID, in.Style, canvas)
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
	var sha string
	artifactCacheHit := false
	// One read validates and hashes the existing file. Equal bytes that do not
	// validate can only be a legacy/partial artifact from an older writer:
	// fall through and replace them with the already-validated content.
	if existing, existingSHA, err := texttracks.ReadValidateAndHashASS(localPath, in.ClipDurationMS); err == nil && string(existing) == content {
		cliprender.RecordSubtitleCacheFacts(localPath, cliprender.SubtitleCacheFacts{ContentCacheHit: contentCacheHit, ArtifactCacheHit: true, Measured: true})
		return &cliprender.SubtitleArtifact{LocalPath: localPath, SHA256: existingSHA, Mode: in.Mode, StyleID: in.StyleID}, nil
	}
	cacheDir := filepath.Join(filepath.Dir(filepath.Dir(in.OutputDir)), "subtitle-cache")
	cachePath := filepath.Join(cacheDir, identity.ArtifactKey+".ass")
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
	if _, writtenSHA, err := texttracks.ReadValidateAndHashASS(localPath, in.ClipDurationMS); err != nil {
		repaired, err = texttracks.RepairASSFile(localPath, in.StyleID, in.ClipDurationMS)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid ASS for asset %q at %s: %v", cliprender.ErrSubtitleCompileUnavailable, in.AssetID, localPath, err)
		}
		if !repaired {
			return nil, fmt.Errorf("%w: invalid ASS for asset %q at %s: %v", cliprender.ErrSubtitleCompileUnavailable, in.AssetID, localPath, err)
		}
		_, writtenSHA, err = texttracks.ReadValidateAndHashASS(localPath, in.ClipDurationMS)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid ASS after repair for asset %q at %s: %v", cliprender.ErrSubtitleCompileUnavailable, in.AssetID, localPath, err)
		}
		sha = writtenSHA
	} else {
		sha = writtenSHA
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

// cliprenderSubtitleLayout resolves the font and size used to budget caption
// lines in real pixels. It mirrors the ASS preset projection so the measured
// box and the burned glyphs describe the same typography.
func cliprenderSubtitleLayout(styleID string, style *scriptpkg.VideoVisualStyleSpec, canvas texttracks.SubtitleCanvas) texttracks.SubtitleLayout {
	preset := scriptpkg.ASSFontPresetFor(styleID)
	layout := texttracks.DefaultSubtitleLayout()
	layout.CanvasWidth = canvas.Width
	layout.CanvasHeight = canvas.Height
	layout.FontFamily = preset.FontName
	layout.FontSizePX = float64(preset.FontSize)
	if style != nil {
		if family := strings.TrimSpace(style.Font); family != "" {
			layout.FontFamily = family
		}
		size := style.FontSizePX
		if size <= 0 {
			size = style.Size
		}
		if size > 0 {
			layout.FontSizePX = size
		}
	}
	return layout
}
