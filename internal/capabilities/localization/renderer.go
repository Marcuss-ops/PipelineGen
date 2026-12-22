package localization

// renderer.go owns the canonical render step of the localization fan-out: the
// seam where a validated LocalizedClipPlan is compiled into the sealed
// deterministic RenderPlan, the translated subtitle track is wired into a
// deterministic ASS, and the Rust render boundary produces the certified local
// bytes — returned as a LocalizedClipArtifact in the RENDERED state.
//
// Pipeline:
//
//	LocalizedClipPlan
//	  ├─ Compiler         → render.RenderPlan (sealed + validated)
//	  ├─ SubtitleWire     → SubtitleAsset (.ass, hash-verified)
//	  └─ RenderPlanExecutor → RenderFacts (RenderingGen → Chronon3D boundary)
//	  → LocalizedClipArtifact{Status: RENDERED}
//
// godlike/06 SSOT (one canonical owner per fact): the renderer makes ZERO
// business selections and never invokes FFmpeg/ffprobe. It delegates to the
// existing deterministic architecture (compiler → render.RenderPlan) and a
// narrow executor port; the composition root wires the Rust boundary. There
// is no ad-hoc FFmpeg path — a localized render flows through the same sealed
// RenderPlan + executor as every other render.

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	cliprender "github.com/Marcuss-ops/PipelineGen/internal/capabilities/cliprender"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/render"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// RenderFacts is the certified outcome of one localized render: the local
// bytes + the media facts the artifact carries. Every field is observed by
// the render boundary (the executor reads the actual output file and reports
// codecs/duration); the renderer never re-derives them.
type RenderFacts struct {
	// RenderJobID is the actual RenderingGen queue job id used for this render.
	// It is the sealed plan revision plus the subtitle ASS digest (see
	// RenderJobID), so a changed ASS is a different remote job instead of a
	// collision with an older render of the same track/style.
	RenderJobID string
	LocalPath   string
	SHA256      string
	SizeBytes   int64
	DurationMS  int64
	VideoCodec  string
	AudioCodec  string
	Backend     string
	Metrics     map[string]float64
	// StorageKey / ArtifactURL / ContentType are the certified durable
	// locator of the same bytes. RenderingGen already uploaded them and
	// reported their identity, so a final-job consumer can hand this locator
	// on without re-reading or re-uploading the generated clip.
	StorageKey  string
	ArtifactURL string
	ContentType string
	// FrameCount / DurationUS / ProfileID / CopyEligible / FirstFrameKeyframe /
	// ClosedGOP are the renderer's copy-readiness certificate for these exact
	// bytes. They travel to the final-job handoff so it can reuse an artifact
	// that matches the scene window without re-probing it.
	FrameCount         int64
	DurationUS         int64
	ProfileID          string
	CopyEligible       bool
	FirstFrameKeyframe bool
	ClosedGOP          bool
	// ExtradataSHA256 is the avcC (SPS/PPS) identity of the certified bytes.
	ExtradataSHA256 string
}

// RenderPlanExecutor executes a sealed render.RenderPlan together with the
// burned subtitle ASS into certified local bytes. The concrete adapter drives
// the RenderingGen → Chronon3D boundary (the only operation that burns ASS
// subtitles); the capability never invokes FFmpeg/ffprobe itself.
type RenderPlanExecutor interface {
	Execute(ctx context.Context, plan render.RenderPlan, subtitle *SubtitleAsset) (RenderFacts, error)
}

// RenderOptions carries every visual layer the executor must fold into the
// sealed ClipRenderPlanV1: watermark (materialized asset + spec + text),
// background (mode + materialized asset for mode=asset), and the subtitle
// visual overrides. All fields are optional; nil/empty means "no such layer".
type RenderOptions struct {
	Watermark      *cliprender.MaterializedAsset
	WatermarkSpec  *cliprender.WatermarkSpec
	Background     *cliprender.MaterializedAsset
	BackgroundMode string
	BackgroundKind string
	// BackgroundBlurPX / BackgroundZoom are the blur_source treatment and
	// reach the sealed clip plan verbatim; zero keeps the renderer default.
	BackgroundBlurPX       float64
	BackgroundZoom         float64
	ForegroundScalePercent int
	SourceFrame            *cliprender.PlanSourceFrame
	Effects                []cliprender.ClipEffectSpec
	Grid                   *cliprender.ClipGridSpec
	SubtitlesStyle         *scriptpkg.VideoVisualStyleSpec
	// VideoOnly renders without an audio stream under the V3 assembly profile.
	VideoOnly bool
	// RequiredExtradataSHA256 pins the avcC the episode assembly requires.
	RequiredExtradataSHA256 string
	// Overlays carries the reused entity overlay lineages this variant
	// composites in the SAME render pass, one per certified overlay.render
	// artifact (a scene's phrase, entity card and keyword are three segments).
	// They are shared by every language variant of a source
	// (language-independent), so each segment is resolved/hashed once and every
	// language reuses those bytes instead of re-rendering the overlay.
	Overlays []cliprender.OverlayRefSpec
}

// ExtendedRenderPlanExecutor is the full-fidelity executor implemented by
// the production clip-render bridge: every visual layer of the plan reaches
// the sealed plan without loss.
type ExtendedRenderPlanExecutor interface {
	RenderPlanExecutor
	ExecuteExtended(ctx context.Context, plan render.RenderPlan, subtitle *SubtitleAsset, opts RenderOptions) (RenderFacts, error)
}

// WatermarkRenderPlanExecutor is the watermark-only executor, kept
// source-compatible with existing tests and non-watermarked callers. New
// callers should prefer ExtendedRenderPlanExecutor so background + subtitle
// style propagate too.
type WatermarkRenderPlanExecutor interface {
	RenderPlanExecutor
	ExecuteWithWatermark(ctx context.Context, plan render.RenderPlan, subtitle *SubtitleAsset, watermark *cliprender.MaterializedAsset, spec *cliprender.WatermarkSpec) (RenderFacts, error)
}

// LocalizedClipRenderer is the canonical render step. It is immutable after
// construction and safe for concurrent Render calls (the scheduler fans out
// one Render per language).
type LocalizedClipRenderer struct {
	compiler Compiler
	wire     *SubtitleWire
	executor RenderPlanExecutor
	// reuseCache is the optional content-addressed reuse seam (render_reuse.go).
	// Nil means "always render", which is the pre-existing behaviour.
	reuseCache RenderReuseCache
	// reuseDir is where a durable cache hit materializes the object-store bytes
	// when the recorded local file is gone. Empty disables hydration: the row is
	// still a hit only if its local file verifies.
	reuseDir string
	flightMu sync.Mutex
	flights  map[string]*renderFlight
}

// NewLocalizedClipRenderer builds the renderer. Fail-closed: all three
// dependencies are mandatory — a renderer that cannot compile, wire
// subtitles, or execute can never produce a certified artifact.
func NewLocalizedClipRenderer(compiler Compiler, wire *SubtitleWire, executor RenderPlanExecutor) (*LocalizedClipRenderer, error) {
	if compiler == nil {
		return nil, fmt.Errorf("localization.NewLocalizedClipRenderer: compiler is required")
	}
	if wire == nil {
		return nil, fmt.Errorf("localization.NewLocalizedClipRenderer: subtitle wire is required")
	}
	if executor == nil {
		return nil, fmt.Errorf("localization.NewLocalizedClipRenderer: render executor is required")
	}
	return &LocalizedClipRenderer{compiler: compiler, wire: wire, executor: executor}, nil
}

// Render compiles the plan, wires the subtitle ASS, executes the render via
// the RenderingGen → Chronon3D boundary, and returns the certified RENDERED artifact. Fail-closed:
// an invalid plan, a compile/wire/execute failure, or incomplete render facts
// all abort before any artifact is produced.
//
// Render matches the scheduler's RenderFunc signature, so the canonical
// fan-out wires it directly: NewScheduler(ctx, renderer.Render, concurrency).
func (r *LocalizedClipRenderer) Render(ctx context.Context, plan LocalizedClipPlan) (LocalizedClipArtifact, error) {
	if r == nil || r.compiler == nil || r.wire == nil || r.executor == nil {
		return LocalizedClipArtifact{Status: LocalizedClipFailed}, fmt.Errorf("localization: renderer is not initialized")
	}
	if err := plan.Validate(); err != nil {
		return LocalizedClipArtifact{Status: LocalizedClipFailed}, fmt.Errorf("localization: render: %w", err)
	}

	// 1. Deterministic render contract (sealed + validated by render.Compile).
	renderPlan, err := r.compiler.Compile(ctx, plan)
	if err != nil {
		return LocalizedClipArtifact{Status: LocalizedClipFailed}, fmt.Errorf("localization: render: compile: %w", err)
	}

	// 2. Translated subtitle ASS, hash-verified against plan.SubtitleSHA256.
	var ass *SubtitleAsset
	if !plan.DisableSubtitleBurn {
		ass, err = r.wire.Wire(ctx, plan)
		if err != nil {
			return LocalizedClipArtifact{Status: LocalizedClipFailed}, fmt.Errorf("localization: render: subtitle wire: %w", err)
		}
	}

	// 3. Content-addressed reuse (render_reuse.go). Checked AFTER the subtitle
	// wire on purpose: a reuse hit must still resolve and verify THIS language's
	// translated track, so cached bytes can never carry a stale or wrong-language
	// subtitle artifact. The reuse key includes the generated ASS digest: the
	// plan fingerprint pins the translated track and style, but not the ASS bytes
	// they produce, so keying on the fingerprint alone would reuse video burned
	// with a different subtitle artifact. Only the GPU half
	// (compile/submit/settle/probe) is skipped, and only against bytes that hash
	// to the certified digest.
	if plan.BypassRenderReuse {
		recordReuseMiss("bypassed_by_invalidation_scope")
	} else {
		// Serialize only equivalent variants. The next caller rechecks the
		// certified cache after the owner has stored its result. Independent
		// variants continue to render concurrently.
		if r.reuseCache != nil {
			release, err := r.acquireRenderFlight(ctx, RenderReuseKey(plan, ass))
			if err != nil {
				return LocalizedClipArtifact{Status: LocalizedClipFailed}, err
			}
			defer release()
		}
		if reused, ok := r.reusedArtifact(ctx, plan, ass); ok {
			return reused, nil
		}
	}

	// 4. Chronon render boundary.
	var facts RenderFacts
	opts := RenderOptions{
		Watermark:               plan.Watermark,
		WatermarkSpec:           plan.WatermarkSpec,
		Background:              plan.Background,
		BackgroundMode:          plan.BackgroundMode,
		BackgroundKind:          plan.BackgroundKind,
		BackgroundBlurPX:        plan.BackgroundBlurPX,
		BackgroundZoom:          plan.BackgroundZoom,
		ForegroundScalePercent:  plan.ForegroundScalePercent,
		SourceFrame:             plan.SourceFrame,
		Effects:                 plan.Effects,
		Grid:                    plan.Grid,
		SubtitlesStyle:          plan.SubtitlesStyle,
		VideoOnly:               plan.VideoOnly,
		RequiredExtradataSHA256: plan.RequiredExtradataSHA256,
		Overlays:                plan.Overlays,
	}
	// hasVisual selects the full-fidelity executor. The overlays belong in this
	// set: an overlay-only clip (no watermark, no background) would otherwise
	// take the plain Execute branch and drop the reused overlays silently.
	// VideoOnly is a render-shape decision the plain Execute branch cannot
	// express (it takes no options), so a video-only plan must always reach the
	// extended executor. Without this a bare clip rendered for a final job kept
	// its source audio and the canonical assembly profile.
	hasVisual := plan.VideoOnly ||
		plan.Watermark != nil ||
		(plan.WatermarkSpec != nil && strings.TrimSpace(plan.WatermarkSpec.Text) != "") ||
		plan.Background != nil || plan.BackgroundMode != "" || plan.ForegroundScalePercent > 0 ||
		plan.SourceFrame != nil ||
		len(plan.Effects) > 0 || plan.Grid != nil ||
		len(plan.Overlays) > 0
	if extended, ok := r.executor.(ExtendedRenderPlanExecutor); ok && hasVisual {
		// Full fidelity: background + subtitle style ride the same sealed
		// render_clip invocation as the watermark (no second pass).
		facts, err = extended.ExecuteExtended(ctx, renderPlan, ass, opts)
	} else if wm, ok := r.executor.(WatermarkRenderPlanExecutor); ok &&
		(plan.Watermark != nil || (plan.WatermarkSpec != nil && strings.TrimSpace(plan.WatermarkSpec.Text) != "")) {
		// Watermark-only path (legacy executors): the sealed WatermarkSpec
		// still reaches the renderer so text overlays are never dropped.
		facts, err = wm.ExecuteWithWatermark(ctx, renderPlan, ass, plan.Watermark, plan.WatermarkSpec)
	} else {
		facts, err = r.executor.Execute(ctx, renderPlan, ass)
	}
	if err != nil {
		return LocalizedClipArtifact{Status: LocalizedClipFailed}, fmt.Errorf("localization: render: execute: %w", err)
	}

	// 5. Fail-closed: the certified facts must be complete (godlike/07 — an
	// artifact is never RENDERED without verified bytes + media facts).
	if facts.LocalPath == "" || !isSHA256Hex(facts.SHA256) || facts.SizeBytes <= 0 || facts.DurationMS <= 0 {
		return LocalizedClipArtifact{Status: LocalizedClipFailed}, fmt.Errorf("localization: render: executor returned incomplete render facts")
	}
	// The certified bytes must carry the variant this episode requires before
	// they are accepted into a timeline or written to the reuse cache. A
	// mismatch is a deterministic failure of this render variant; storing it
	// would let a later cache hit serve incompatible bytes again.
	if err := renderFactsSatisfyVariant(plan, facts); err != nil {
		return LocalizedClipArtifact{Status: LocalizedClipFailed}, fmt.Errorf("localization: render: %w", err)
	}

	// Record the certified bytes so the next identical plan skips this render
	// (fail-soft: a cache write failure never fails the artifact, see
	// render_reuse.go).
	r.storeRendered(ctx, plan, ass, facts)

	planRevision := renderPlan.Revision
	if strings.TrimSpace(facts.RenderJobID) != "" {
		planRevision = facts.RenderJobID
	}
	var subtitlePath, subtitleSHA256 string
	if ass != nil {
		subtitlePath, subtitleSHA256 = ass.LocalPath, ass.SHA256
	}
	return LocalizedClipArtifact{
		Version:         LocalizedClipArtifactVersion,
		JobID:           plan.JobID,
		SceneID:         plan.SceneID,
		ClipID:          plan.ClipID,
		Language:        plan.TargetLanguage,
		PlanFingerprint: plan.Fingerprint,
		// The render job identity travels with the certified bytes so a run
		// result can name the render that produced them (previously it was
		// only observable as a `plan_revision` line in the master log).
		PlanRevision:   planRevision,
		LocalPath:      facts.LocalPath,
		SubtitlePath:   subtitlePath,
		SubtitleSHA256: subtitleSHA256,
		SHA256:         facts.SHA256,
		SizeBytes:      facts.SizeBytes,
		StorageKey:     facts.StorageKey,
		ArtifactURL:    facts.ArtifactURL,
		ContentType:    facts.ContentType,
		DurationMS:     facts.DurationMS,
		// Copy-readiness certificate of the exact bytes above, relayed so a
		// final-job consumer does not have to download and probe them again.
		FrameCount:         facts.FrameCount,
		DurationUS:         facts.DurationUS,
		ProfileID:          facts.ProfileID,
		CopyEligible:       facts.CopyEligible,
		FirstFrameKeyframe: facts.FirstFrameKeyframe,
		ClosedGOP:          facts.ClosedGOP,
		ExtradataSHA256:    facts.ExtradataSHA256,
		VideoCodec:         facts.VideoCodec,
		AudioCodec:         facts.AudioCodec,
		Backend:            facts.Backend, MetricsJSON: metricsJSON(facts.Metrics),
		Status: LocalizedClipRendered,
		// Fresh bytes: name the origin so a consumer never has to guess it from
		// the presence or absence of timing metrics.
		RenderSource: RenderSourceFreshGPU,
	}, nil
}

// RenderJobID derives the RenderingGen queue job id for a localized render.
//
// The sealed plan revision is the content identity of the INPUTS the plan
// fingerprints (source, track, style, renderer). The burned subtitle ASS is an
// OUTPUT of those inputs, and its bytes are only known after the subtitle wire
// runs. Two plans can therefore share a revision while carrying different ASS
// bytes (for example after an ASS layout change): submitting the bare revision
// would either collide with a completed job or reuse video burned with the old
// subtitles. Appending the ASS digest makes the render job, the reuse key and
// the certified artifact name the exact subtitle artifact that was rendered.
func RenderJobID(revision, assSHA256 string) string {
	revision = strings.TrimSpace(revision)
	assSHA256 = strings.ToLower(strings.TrimSpace(assSHA256))
	if len(assSHA256) > 16 {
		assSHA256 = assSHA256[:16]
	}
	if revision == "" || assSHA256 == "" {
		return revision
	}
	return revision + ":ass:" + assSHA256
}

// RenderReuseKey is the content-addressed cache key of a localized render. It
// extends the plan fingerprint with the generated ASS digest so a cache hit can
// only return video burned with THIS subtitle artifact.
func RenderReuseKey(plan LocalizedClipPlan, ass *SubtitleAsset) string {
	key := strings.TrimSpace(plan.Fingerprint)
	if ass != nil && strings.TrimSpace(ass.SHA256) != "" {
		key += ":ass:" + strings.ToLower(strings.TrimSpace(ass.SHA256))
	}
	if required := normalizeRequiredExtradata(plan.RequiredExtradataSHA256); required != "" {
		key += ":avcc:" + required
	}
	return key
}

func metricsJSON(metrics map[string]float64) string {
	if len(metrics) == 0 {
		return ""
	}
	b, err := json.Marshal(metrics)
	if err != nil {
		return ""
	}
	return string(b)
}
