package localization

// compiler.go owns the canonical LocalizedClipPlan → render.RenderPlan
// compiler. It is the single seam between the localization contract and the
// existing deterministic render architecture:
//
//	LocalizedClipPlan
//	        ↓
//	LocalizedClipCompiler
//	        ↓
//	render.RenderPlan (sealed: ManifestSHA256 + PlanSHA256 + Validate)
//	        ↓
//	Rust executor
//
// godlike/06 SSOT (one canonical owner per fact): the compiler NEVER calls
// FFmpeg/ffprobe directly. It resolves the plan's references into concrete
// render facts through narrow ports, then delegates to render.Compile — so a
// localized render flows through the same sealed RenderPlan (ExecutionPolicy,
// Manifest, PlanSHA256, Validate, Seal) as every other render instead of
// bypassing the deterministic architecture with an ad-hoc ffmpeg invocation.

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/render"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// Compiler compiles a LocalizedClipPlan into the canonical sealed
// render.RenderPlan. The plan is the deterministic contract the Rust executor
// consumes; the compiler performs no rendering.
type Compiler interface {
	Compile(ctx context.Context, localized LocalizedClipPlan) (render.RenderPlan, error)
}

// SourceResolver resolves the source clip referenced by a LocalizedClipPlan
// into its local render facts (verified path + content hash + rational frame
// rate). The compiler never resolves paths itself and never runs ffprobe.
type SourceResolver interface {
	ResolveSource(ctx context.Context, assetID string) (SourceFacts, error)
}

// SourceFacts is the resolved source-clip identity the compiler needs to
// build the render plan. It carries no technology-specific types (no FFmpeg,
// no filesystem handle) — only the verified path, hash, duration, and frame
// rate.
type SourceFacts struct {
	AssetID    string
	LocalPath  string
	SHA256     string
	DurationMS int64
	FrameRate  audio.FrameRate
}

// CompilerConfig pins the deterministic, deployment-scoped render facts that
// the LocalizedClipPlan references by hash. It is shared by every localized
// render in one composition root — NOT per-plan.
type CompilerConfig struct {
	// WorkDir is the scratch root where the rendered output lands. Empty
	// yields a bare relative filename.
	WorkDir string
	// EncoderPolicyHash is the canonical 64-hex SHA-256 of the encoder policy
	// (preset / CRF / pixel format) applied to every localized render. It
	// enters the render ExecutionPolicy, so a policy change invalidates every
	// cached localized artifact.
	EncoderPolicyHash string
}

// LocalizedClipCompiler is the canonical Compiler implementation. It is
// immutable after construction and safe for concurrent Compile calls.
type LocalizedClipCompiler struct {
	sources SourceResolver
	config  CompilerConfig
}

// NewLocalizedClipCompiler builds the canonical compiler. Fail-closed: a nil
// source resolver is rejected at construction (a compiler that cannot resolve
// the source can never produce a valid plan).
func NewLocalizedClipCompiler(sources SourceResolver, config CompilerConfig) (*LocalizedClipCompiler, error) {
	if sources == nil {
		return nil, fmt.Errorf("localization.NewLocalizedClipCompiler: source resolver is required")
	}
	return &LocalizedClipCompiler{sources: sources, config: config}, nil
}

// Compile validates the plan (fail-closed), resolves the source, and produces
// a sealed render.RenderPlan via render.Compile. The returned plan is fully
// validated: its ManifestSHA256 and PlanSHA256 are computed by render.Seal and
// re-checked by render.Validate before it is returned.
func (c *LocalizedClipCompiler) Compile(ctx context.Context, localized LocalizedClipPlan) (render.RenderPlan, error) {
	if c == nil || c.sources == nil {
		return render.RenderPlan{}, fmt.Errorf("localization: compile: compiler is not initialized")
	}
	if err := localized.Validate(); err != nil {
		return render.RenderPlan{}, fmt.Errorf("localization: compile: %w", err)
	}

	src, err := c.sources.ResolveSource(ctx, localized.SourceAssetID)
	if err != nil {
		return render.RenderPlan{}, fmt.Errorf("localization: compile: resolve source %s: %w", localized.SourceAssetID, err)
	}
	// godlike/07 fail-closed: the resolved bytes must match the plan's
	// SourceSHA256, or the render would read different bytes than the plan
	// fingerprints.
	if src.SHA256 != localized.SourceSHA256 {
		return render.RenderPlan{}, fmt.Errorf("localization: compile: source sha256 mismatch for %s: resolved %q, plan %q", localized.SourceAssetID, src.SHA256, localized.SourceSHA256)
	}
	if err := src.FrameRate.Validate(); err != nil {
		return render.RenderPlan{}, fmt.Errorf("localization: compile: invalid source frame rate: %w", err)
	}

	// A localized render plays the source clip in full: one timeline segment
	// covering the plan duration, one video source, silence as the (empty)
	// audio intent — the source's own audio is preserved by the render pass,
	// never re-synthesized here.
	durationUS := localized.DurationMS * 1000
	sourceInUS := localized.SourceInMS * 1000
	if sourceInUS < 0 {
		sourceInUS = 0
	}
	timeline := audio.CanonicalTimeline{
		Version:    audio.TimelineVersion,
		DurationUS: durationUS,
		Segments: []audio.TimelineSegment{{
			ID:              localized.ClipID,
			Index:           0,
			TimelineStartUS: 0,
			DurationUS:      durationUS,
			Video: audio.VideoSegment{
				AssetID:          localized.SourceAssetID,
				SourceInUS:       sourceInUS,
				SourceDurationUS: durationUS,
			},
			Audio: audio.AudioIntent{Mode: audio.AudioSilence},
		}},
	}

	// The manifest frame count is the deterministic number of frames the
	// timeline occupies at the source frame rate — the source plays in full,
	// so the referenced source range is exactly [0, durationFrames).
	resolver, err := audio.NewFrameResolver(src.FrameRate)
	if err != nil {
		return render.RenderPlan{}, fmt.Errorf("localization: compile: frame resolver: %w", err)
	}
	if _, err := resolver.FrameCountForDuration(durationUS); err != nil {
		return render.RenderPlan{}, fmt.Errorf("localization: compile: duration frames: %w", err)
	}
	// The manifest frame count describes the WHOLE source asset so a window
	// that starts after 0 passes render.Validate's in-frame+frame-count bound.
	assetDurationUS := src.DurationMS * 1000
	if assetDurationUS < sourceInUS+durationUS {
		assetDurationUS = sourceInUS + durationUS
	}
	assetFrames, err := resolver.FrameCountForDuration(assetDurationUS)
	if err != nil {
		return render.RenderPlan{}, fmt.Errorf("localization: compile: source asset frames: %w", err)
	}

	outputPath, err := c.outputPath(localized)
	if err != nil {
		return render.RenderPlan{}, fmt.Errorf("localization: compile: output path: %w", err)
	}
	plan, err := render.Compile(render.CompileInput{
		JobID:      localized.JobID,
		Revision:   localizedRevision(localized),
		OutputPath: outputPath,
		FrameRate:  src.FrameRate,
		Timeline:   timeline,
		Manifest: []render.AssetManifestEntry{{
			AssetID:    localized.SourceAssetID,
			Path:       src.LocalPath,
			SHA256:     src.SHA256,
			FrameCount: assetFrames,
		}},
		ExecutionPolicy: &render.RenderExecutionPolicy{
			// A localized clip always burns subtitles into the video, so the
			// source is never stream-copyable: it is re-encoded.
			AllowStreamCopy:   false,
			TargetProfileHash: canonicalSHA256(localized.OutputProfileHash),
			RendererVersion:   localized.RendererVersion,
			EncoderPolicyHash: c.config.EncoderPolicyHash,
		},
	})
	if err != nil {
		return render.RenderPlan{}, fmt.Errorf("localization: compile: %w", err)
	}
	return plan, nil
}

// localizedCompilerRevision is the compiler behavior revision that owns the
// variant layout. It is part of both the render identity and the output path
// key so a compiler change can never reuse an old variant path.
const localizedCompilerRevision = "overlay-v7"

// localizedVariantLayoutVersion is the versioned directory prefix under the
// work directory. Every localized variant lands in variants/v2/<key>.mp4.
const localizedVariantLayoutVersion = "variants/v2"

// localizedVariantKeyVersion separates variant-key derivation from raw
// fingerprint hashing.
const localizedVariantKeyVersion = "localized-variants/v2"

// LocalizedVariantKey returns the versioned, full-fingerprint key of one
// localized variant. The fingerprint is verified against the canonical plan
// fingerprint; a missing fingerprint is computed from the plan, while a
// mismatching one is rejected fail-closed.
func LocalizedVariantKey(localized LocalizedClipPlan) (string, error) {
	canonical := Fingerprint(localized)
	stored := strings.TrimSpace(localized.Fingerprint)
	if stored != "" && !strings.EqualFold(stored, canonical) {
		return "", fmt.Errorf("localized variant fingerprint mismatch: stored %q, canonical %q", stored, canonical)
	}
	return digest.SHA256String(strings.Join([]string{
		localizedVariantKeyVersion,
		localizedCompilerRevision,
		canonical,
	}, "\x00")), nil
}

// VariantOutputPath returns the deterministic, collision-free path of one
// localized variant under root: variants/v2/<digest>.mp4. The digest covers the
// compiler revision and the FULL canonical fingerprint, so two windows of the
// same clip never share a path even when clip id, language and duration match.
func VariantOutputPath(root string, localized LocalizedClipPlan) (string, error) {
	key, err := LocalizedVariantKey(localized)
	if err != nil {
		return "", err
	}
	name := key + ".mp4"
	if strings.TrimSpace(root) == "" {
		return filepath.Join(localizedVariantLayoutVersion, name), nil
	}
	return filepath.Join(root, localizedVariantLayoutVersion, name), nil
}

// outputPath derives the deterministic output path from the plan identity and
// target language, under the configured work dir.
func (c *LocalizedClipCompiler) outputPath(localized LocalizedClipPlan) (string, error) {
	root := ""
	if c != nil {
		root = c.config.WorkDir
	}
	return VariantOutputPath(root, localized)
}

// localizedRevision derives a deterministic, human-readable render revision
// from the plan identity. It is stable across re-runs of the same plan.
//
// The revision IS the RenderingGen queue job id (cliprender's plan.RunID, see
// continuation.go), and that id must survive being used as ONE filename
// component in the worker workspace: RenderingGen's ValidateJobID admits
// letters, digits, marks and `-`/`_`/`.`/`:` only, and names colon or dash as
// the producer separators. A `/` here failed EVERY localized clip render at
// workspace materialization (observed live 2026-10-10: "workspace: invalid
// job id ... contains unsupported character '/'") after RenderingGen tightened
// the id contract on 2026-10-09.
func localizedRevision(localized LocalizedClipPlan) string {
	// The queue job identity must change when visual inputs change. Keeping
	// only clip/language here silently reuses an older completed artifact and
	// makes watermark/font/subtitle fixes invisible on reruns.
	fingerprint := strings.TrimSpace(localized.Fingerprint)
	if len(fingerprint) > 16 {
		fingerprint = fingerprint[:16]
	}
	// Include the concrete overlay compiler revision so renderer fixes cannot
	// silently reuse an artifact produced by an older worker binary.
	//
	// overlay-v4 (2026-11-14): the source resolver now normalizes ffprobe's
	// noisy avg_frame_rate to a bounded rational before the plan is sealed.
	// The render canvas therefore changed for sources whose average rate
	// exceeded 1001/1; reusing a v3 job id would collide with a request built
	// from the pre-fix plan.
	//
	// overlay-v5 (2026-11-21): the ASS generator changed with the font fix
	// (`ResolveFontPreset` honours `oswald` instead of silently falling back to
	// Montserrat). The ASS digest is NOT part of the sealed revision, and the
	// `:ass:` suffix on the queue id is only applied when the subtitle asset
	// already carries a SHA — for a localized clip the ASS is produced inside
	// cliprender.Compile, after this revision is computed. Every cached v4
	// artifact therefore collided with the new compiled plan and the submit
	// failed closed with an identity conflict that no rerun could clear.
	//
	// overlay-v6 (2026-11-25): RenderingGen may retain a completed queue row
	// after its object-store artifact has expired. Such a row replays a valid
	// certificate with an unusable URL, so localization fails during
	// materialization and cannot recover by resubmitting the same idempotency
	// key. Bump the render identity to force a fresh certified artifact.
	// overlay-v7 (2026-12-06): cancelled queue rows are terminal and cannot be
	// retried. A localized clip was cancelled during the host reboot; a normal
	// PipelineGen retry therefore replayed the same terminal row. Bump the
	// identity so the unchanged visual plan is submitted as a fresh queue job.
	return localized.ClipID + ":" + localized.TargetLanguage + ":" + localizedCompilerRevision + ":" + fingerprint
}

// canonicalSHA256 folds an opaque profile/style hash string into a canonical
// 64-hex SHA-256, the shape render.RenderExecutionPolicy requires for its
// target-profile hash. Deterministic: the same string always folds to the
// same digest. Delegates to kernel/digest (SSOT).
func canonicalSHA256(s string) string {
	return digest.SHA256String(s)
}
