package renderqueue

// overlay_render_cache.go owns the CONTENT-ADDRESSED reuse contract for
// per-item overlay clips.
//
// A certified overlay clip is fully determined by its RenderKey (item content:
// template, text, params, asset digests, timing, canvas) plus the plan-level
// render context (background/source, animation policies, foreground scale,
// media contract) and the renderer build that produced it. A batch key hashes
// each member's render key and z-order into the same context. RenderingGen
// never needs the producing run identity: the same key names the same pixels.
//
// Before this file there was no index from RenderKey to the artifact it
// produced, so every retry, every rerun and every incremental golden run
// recompiled and re-rendered an identical clip. The cache stores only the
// certified locator (URL + SHA-256 + size) — the bytes already live in the
// object store under their content address — and the enqueuer treats a hit as
// a completed render, while still running this run's publication step.
//
// Failure posture: a cache is an optimization, never a dependency. A lookup
// error, a missing object behind a cached locator, or a disabled cache all
// degrade to a normal render. Only a certifiably wrong artifact is never
// served: every cached locator is validated (SHA-256 shape, http(s) URL,
// positive size) before it can become a RenderReference.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/script/renderqueue"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/buildinfo"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/observability"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/rendercacheinfo"
)

// OverlayRenderCacheKillSwitch disables the cache when set to 0/false/no/off.
// Default is enabled: the cache can only avoid deterministic work, and every
// path degrades to a normal render.
const OverlayRenderCacheKillSwitch = rendercacheinfo.KillSwitchEnv

// OverlayRenderCacheEpochEnv overrides the deployment epoch mixed into every
// key. Operators bump it after a renderer upgrade that is not visible in the
// pipeline binary (for example a new Chronon build on the render worker).
const OverlayRenderCacheEpochEnv = "PIPELINEGEN_OVERLAY_CACHE_EPOCH"

// OverlayRenderCacheBitstreamLaneEnv overrides the decoder-configuration lane
// the cache is allowed to store and serve. Default is the canonical libx264
// avcC; a deployment that produces another CERTIFIED lane (for example the
// measured fixed-GOP NVENC avcC) must set it explicitly, and the value is part
// of the key so the two lanes can never alias.
const OverlayRenderCacheBitstreamLaneEnv = "VELOX_OVERLAY_CACHE_BITSTREAM_LANE"

// OverlayRenderCacheEncoderPolicyEnv is the hash of RenderingGen's encoder
// policy (native_avcc_sha256 + profile), read from /health. Mixing it into the
// epoch invalidates rows when the worker's policy changes.
const OverlayRenderCacheEncoderPolicyEnv = "PIPELINEGEN_OVERLAY_CACHE_ENCODER_POLICY_SHA256"

// OverlayRenderCacheKey and its methods are owned by the kernel renderqueue
// package so the SQLite adapter implements the port without a capability import.
type OverlayRenderCacheKey = renderqueue.OverlayRenderCacheKey

type OverlayRenderCache = renderqueue.OverlayRenderCache

// OverlayArtifactProber verifies that a cached locator still resolves in the
// object store. The cache is an index, not a second copy: the bytes live in a
// store with its own retention policy, so a hit is only a hit when the object
// is still there. Kernel-owned port (aliased), so the adapter implements it
// without importing this capability package.
type OverlayArtifactProber = renderqueue.OverlayArtifactProber

// OverlayRenderCacheEnabled reports the kill-switch state. Only an explicit
// 0/false/no/off disables it; an unset or empty value keeps the cache on.
func OverlayRenderCacheEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(OverlayRenderCacheKillSwitch))) {
	case "0", "false", "no", "off", "disabled":
		return false
	default:
		return true
	}
}

// OverlayRenderCacheEpoch returns the deployment epoch mixed into every key.
// Explicit override wins. Otherwise the epoch is the SOURCE identity, never the
// clock: rebuilds of identical source produce identical pixels, so they must
// share cache rows. make/build.mk stamps BuildTime with `date -u` at every
// build; mixing that wall clock in invalidated the whole cache on every
// recompile and limited reuse to retries of one binary — exactly the reruns
// the cache exists for were re-rendered. A dirty tree is different bytes with
// the same commit, so it keys on the executable digest instead. Worker-side
// Chronon upgrades invisible to this binary remain the operator's lever (the
// env var).
func OverlayRenderCacheEpoch() string {
	epoch := strings.TrimSpace(os.Getenv(OverlayRenderCacheEpochEnv))
	if epoch == "" {
		epoch = overlayRenderCacheEpochFromIdentity(buildinfo.Current())
	}
	if policy := strings.ToLower(strings.TrimSpace(os.Getenv(OverlayRenderCacheEncoderPolicyEnv))); policy != "" {
		return epoch + "+enc:" + policy
	}
	return epoch
}

// OverlayRenderCacheBitstreamLane is the only decoder configuration this cache
// may store or serve. A malformed override is ignored rather than allowed to
// poison the index with an unverifiable lane.
func OverlayRenderCacheBitstreamLane() string {
	lane := strings.ToLower(strings.TrimSpace(os.Getenv(OverlayRenderCacheBitstreamLaneEnv)))
	if len(lane) == 64 && digest.IsCanonicalSHA256(lane) {
		return lane
	}
	return kernelmedia.CanonicalVideoExtradataSHA256
}

func overlayArtifactMatchesLane(artifact *contract.RenderArtifact, lane string) bool {
	if artifact == nil || len(strings.TrimSpace(lane)) != 64 {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(artifact.ExtradataSHA256), strings.TrimSpace(lane))
}

// overlayRenderCacheEpochFromIdentity is the pure half of
// OverlayRenderCacheEpoch so the clock-independence rule is testable without a
// real binary or the current checkout's dirty state.
func overlayRenderCacheEpochFromIdentity(identity buildinfo.Identity) string {
	commit := strings.TrimSpace(identity.GitCommitFull)
	if commit != "" && !identity.GitDirty {
		return commit
	}
	if sha := strings.TrimSpace(identity.BinarySHA256); sha != "" {
		if len(sha) > 16 {
			sha = sha[:16]
		}
		return "binary:" + sha
	}
	if commit != "" {
		return commit + "+dirty"
	}
	return "v1"
}

// overlayRenderCacheKeyForPlan derives a content-addressed cache identity for
// per-item overlay clips. A cache key includes every
// ordered item identity/render key plus the shared plan context, so a cached
// composition can never satisfy a different grouping or z-order.
func overlayRenderCacheKeyForPlan(plan capmodel.OverlayPlan, epoch string) (OverlayRenderCacheKey, bool) {
	if len(plan.Items) == 0 {
		return OverlayRenderCacheKey{}, false
	}
	var renderKey string
	if len(plan.Items) == 1 {
		item := plan.Items[0]
		if normalizedPlan, normalizedItem, ok := languageIndependentImageInput(plan, item); ok {
			// This artifact is an image-only alpha clip. Its visual pixels do not
			// depend on the language's absolute timeline offset or whole-script
			// seed, so address it by the image item itself and its frame-duration
			// bucket. Any text-bearing item continues to use its exact RenderKey.
			plan, item = normalizedPlan, normalizedItem
			renderKey = capmodel.ComputeRenderKey(plan, item)
		} else {
			renderKey = strings.ToLower(strings.TrimSpace(item.RenderKey))
		}
		if renderKey == "" {
			renderKey = capmodel.ComputeRenderKey(plan, item)
		}
	} else {
		parts := []string{"overlay-render-batch/v1"}
		for index, item := range plan.Items {
			itemKey := strings.ToLower(strings.TrimSpace(item.RenderKey))
			if itemKey == "" {
				itemKey = capmodel.ComputeRenderKey(plan, item)
			}
			if len(itemKey) != 64 || !digest.IsCanonicalSHA256(itemKey) {
				return OverlayRenderCacheKey{}, false
			}
			parts = append(parts, fmt.Sprintf("%d:%s:%s", index, strings.TrimSpace(item.ID), itemKey))
		}
		renderKey = digest.SHA256String(strings.Join(parts, "\x00"))
	}
	if len(renderKey) != 64 || !digest.IsCanonicalSHA256(renderKey) {
		return OverlayRenderCacheKey{}, false
	}
	contextHash := overlayPlanRenderContextDigest(plan)
	if contextHash == "" {
		return OverlayRenderCacheKey{}, false
	}
	key := OverlayRenderCacheKey{
		RenderKey:   renderKey,
		PlanContext: contextHash,
		Epoch:       strings.TrimSpace(epoch),
	}
	if key.Epoch == "" {
		key.Epoch = OverlayRenderCacheEpoch()
	}
	if err := key.Validate(); err != nil {
		return OverlayRenderCacheKey{}, false
	}
	return key, true
}

// languageIndependentImageInput returns an image-only item normalized to the
// exact output frame count. Timeline start and whole-plan duration are not
// rendered into a standalone transparent image clip; translated captions,
// entity cards, maps and image chains retain their exact identities.
func languageIndependentImageInput(plan capmodel.OverlayPlan, item capmodel.OverlayItem) (capmodel.OverlayPlan, capmodel.OverlayItem, bool) {
	if !strings.EqualFold(strings.TrimSpace(item.Kind), "image") ||
		strings.TrimSpace(item.Text) != "" || strings.TrimSpace(item.EntityCaption) != "" ||
		strings.TrimSpace(item.EntityStyleID) != "" || item.Frame != nil || item.Map != nil ||
		strings.TrimSpace(item.CaptionMotionID) != "" || len(item.CaptionMotionParams) != 0 ||
		strings.TrimSpace(item.CaptionFontFamily) != "" || strings.TrimSpace(item.CaptionLayout) != "" ||
		strings.TrimSpace(item.CaptionColor) != "" || len(item.AssetRefs) == 0 || plan.FPSNum <= 0 || plan.FPSDen <= 0 {
		return capmodel.OverlayPlan{}, capmodel.OverlayItem{}, false
	}
	durationUS := item.DurationUS
	if durationUS <= 0 {
		durationUS = (item.EndMs - item.StartMs) * 1000
	}
	if durationUS <= 0 {
		return capmodel.OverlayPlan{}, capmodel.OverlayItem{}, false
	}
	frameUSNumerator := int64(1_000_000) * int64(plan.FPSDen)
	frameDenominator := int64(plan.FPSNum)
	frames := (durationUS*frameDenominator + frameUSNumerator - 1) / frameUSNumerator
	if frames <= 0 {
		return capmodel.OverlayPlan{}, capmodel.OverlayItem{}, false
	}
	// Ceiling to a whole frame is the renderer's actual duration bucket; two
	// localized timelines that request the same number of frames render the
	// same standalone clip even if their source offsets differ by microseconds.
	bucketUS := (frames*frameUSNumerator + frameDenominator - 1) / frameDenominator
	item.StartMs = 0
	item.EndMs = (bucketUS + 999) / 1000
	item.StartUS = 0
	item.DurationUS = bucketUS
	item.RenderKey = ""
	plan.DurationMS = 0
	plan.EntityVariationSeed = ""
	return plan, item, true
}

// overlayPlanRenderContextDigest hashes the plan-level facts that change the
// pixels but are NOT part of an item's RenderKey: background/source, canvas
// floor, foreground scale, entity variation seed, media
// contract, and the item field RenderKey does not carry (Kind). It deliberately
// excludes plan identity, Drive routing and
// producer-only fields, so two runs that render the same clip agree.
//
// RenderKey itself is left untouched: persisted plans carry their RenderKey in
// durable checkpoints and Validate re-computes it, so extending that hash would
// invalidate every stored plan. The context digest is where new render inputs
// are added safely.
func overlayPlanRenderContextDigest(plan capmodel.OverlayPlan) string {
	if !overlayPlanCacheAssetsIdentified(plan) {
		return ""
	}
	renderer := strings.TrimSpace(plan.RendererVersion)
	if renderer == "" {
		renderer = "chronon"
	}
	context := struct {
		CacheVersion    int    `json:"cache_version"`
		SchemaVersion   string `json:"schema_version"`
		Renderer        string `json:"renderer"`
		Width           int    `json:"width"`
		Height          int    `json:"height"`
		FPSNum          int    `json:"fps_num"`
		FPSDen          int    `json:"fps_den"`
		DurationMS      int64  `json:"duration_ms,omitempty"`
		ForegroundScale int    `json:"foreground_scale_percent"`
		EntitySeed      string `json:"entity_variation_seed"`
		MediaContract   string `json:"media_contract"`
		// OutputProfileID is part of the identity: an artifact certified under
		// one profile must never satisfy a plan that requests another. Empty
		// omits the key, so plans that declare no profile keep their historical
		// render keys byte for byte.
		OutputProfileID string `json:"output_profile_id,omitempty"`
		// BitstreamLane is the canonical SPS/PPS lane identity. An overlay
		// artifact is a SOURCE that the final-job fragment producer may
		// normalize, so this is a lane fact, not a claim that these bytes
		// already carry the hash. It still invalidates rows written before the
		// canonical lane existed, which is the cache hazard being closed.
		BitstreamLane string `json:"bitstream_lane,omitempty"`
		// Policies keeps the retired pre-v2 wire in the cache identity so a
		// historical plan cannot alias one that never carried it.
		SourceSHA256 string                    `json:"source_sha256"`
		Background   *overlayCacheBG           `json:"background"`
		ItemKind     string                    `json:"item_kind"`
		Items        []overlayCacheItemContext `json:"items,omitempty"`
		// MapBackend is the resolved dynamic-map backend. It is stamped onto
		// the plan AFTER the item's RenderKey was computed, so it must be
		// hashed here or a python-backend clip could satisfy a native-backend
		// request (different renderer, different pixels).
		MapBackend string `json:"map_backend,omitempty"`
		// SamplingIdentity carries the worker's entity-style sampling seed
		// (stable plan identity + video id + item id) for items that opt into
		// entity style
		// selection. Those items are NOT content-addressed across plans: the
		// worker samples a style per plan identity even when the item bytes are
		// identical, so reusing another plan's artifact would silently change
		// the selected style. For those items reuse is limited to retries of
		// the same plan, which is still the expensive case.
		SamplingIdentity string `json:"sampling_identity,omitempty"`
	}{
		// 3 also invalidates rows created before the canonical bitstream lane.
		// 4 invalidates renders produced before the corrected text/shape
		// canvas-coordinate conversion was deployed. A renderer code change
		// must advance this identity whenever the environment epoch cannot be
		// updated in lockstep with the pipeline service. 9 invalidates the
		// screen-space TextRun placement that dropped explicit canvas anchors.
		// 10 invalidates corrected overlay text alignment; 11 converts
		// documentary marker positions from canvas pixels to centre-relative
		// screen coordinates; 12 keeps screen-space phrase motion off glyph
		// transforms that move the text box out of frame. 13 invalidates the
		// planner's entrance/geometry change: entrances now span about a third
		// of the visible window (8→20 frames), single images carry centered
		// params instead of the right-anchored preset, maps hold 2 s and entity
		// cards are capped at 5 s. Rows written with the old pixels must not be
		// reused.
		// 15 requires the certified avcC identity on every stored artifact:
		// before it, a row could be served to a copy-only lane whose decoder
		// configuration it did not match (fee628… vs 7201ce…).
		CacheVersion:    15,
		SchemaVersion:   strings.TrimSpace(plan.SchemaVersion),
		Renderer:        renderer,
		Width:           plan.Width,
		Height:          plan.Height,
		FPSNum:          plan.FPSNum,
		FPSDen:          plan.FPSDen,
		DurationMS:      plan.DurationMS,
		ForegroundScale: plan.ForegroundScalePercent,
		EntitySeed:      strings.TrimSpace(plan.EntityVariationSeed),
		MediaContract:   strings.TrimSpace(plan.MediaContract),
		OutputProfileID: strings.TrimSpace(plan.OutputProfileID),
		BitstreamLane:   OverlayRenderCacheBitstreamLane(),
		Background:      overlayCacheBackground(plan.Background),
	}
	if plan.Source != nil {
		context.SourceSHA256 = strings.ToLower(strings.TrimSpace(plan.Source.SHA256))
	}
	if len(plan.Items) == 1 {
		item := plan.Items[0]
		context.ItemKind = strings.TrimSpace(item.Kind)
		if backend, ok := item.Params["map_backend"].(string); ok {
			context.MapBackend = strings.TrimSpace(backend)
		}
		if strings.TrimSpace(item.EntityStyleID) != "" {
			context.EntitySeed = strings.TrimSpace(plan.EntityVariationSeed)
			context.SamplingIdentity = strings.Join([]string{
				samplingPlanIdentity(plan), strings.TrimSpace(plan.VideoID), strings.TrimSpace(item.ID),
			}, "\x00")
		}
	} else if len(plan.Items) > 1 {
		context.Items = make([]overlayCacheItemContext, 0, len(plan.Items))
		for _, item := range plan.Items {
			fact := overlayCacheItemContext{ID: strings.TrimSpace(item.ID), Kind: strings.TrimSpace(item.Kind)}
			if backend, ok := item.Params["map_backend"].(string); ok {
				fact.MapBackend = strings.TrimSpace(backend)
			}
			if strings.TrimSpace(item.EntityStyleID) != "" {
				fact.SamplingIdentity = strings.Join([]string{
					samplingPlanIdentity(plan), strings.TrimSpace(plan.VideoID), strings.TrimSpace(item.ID),
				}, "\x00")
			}
			context.Items = append(context.Items, fact)
		}
	}
	raw, err := json.Marshal(context)
	if err != nil {
		return ""
	}
	return digest.SHA256Bytes(raw)
}

// overlayPlanCacheAssetsIdentified prevents mutable URLs or incomplete hashes
// from aliasing different source, background or item pixels in a reusable row.
// Rendering remains available when an asset lacks a content address.
func overlayPlanCacheAssetsIdentified(plan capmodel.OverlayPlan) bool {
	valid := func(raw string) bool {
		sha := strings.ToLower(strings.TrimSpace(raw))
		return len(sha) == 64 && digest.IsCanonicalSHA256(sha)
	}
	if plan.Source != nil && !valid(plan.Source.SHA256) {
		return false
	}
	if plan.Background != nil {
		for _, ref := range plan.Background.AssetRefs {
			if !valid(ref.SHA256) {
				return false
			}
		}
	}
	for _, item := range plan.Items {
		for _, ref := range item.AssetRefs {
			if !valid(ref.SHA256) {
				return false
			}
		}
	}
	return true
}

// samplingPlanIdentity mirrors the worker's entity-style sample base
// (RenderingGen internal/overlay/entity_style.go, entityStyleSampleKey): the
// plan's STABLE creative identity — the producer project, falling back to the
// plan id — never the run identity. Plan ids are per-run (run_f…), so hashing
// them here would name the same pixels differently on every retry and defeat
// the reuse this cache exists for.
func samplingPlanIdentity(plan capmodel.OverlayPlan) string {
	if id := strings.TrimSpace(plan.ProjectID); id != "" {
		return id
	}
	return strings.TrimSpace(plan.PlanID)
}

type overlayCacheItemContext struct {
	ID               string `json:"id"`
	Kind             string `json:"kind,omitempty"`
	MapBackend       string `json:"map_backend,omitempty"`
	SamplingIdentity string `json:"sampling_identity,omitempty"`
}

// overlayCacheBG is the render-relevant projection of a background. Asset
// references preserve their order because the renderer selects the first one;
// producer-only paths and URLs are excluded because the worker resolves by address.
type overlayCacheBG struct {
	Kind    string    `json:"kind"`
	Color   []float64 `json:"color,omitempty"`
	Fit     string    `json:"fit,omitempty"`
	Opacity *float64  `json:"opacity,omitempty"`
	Loop    bool      `json:"loop"`
	Style   string    `json:"style,omitempty"`
	Assets  []string  `json:"assets,omitempty"`
}

func overlayCacheBackground(bg *capmodel.OverlayBackground) *overlayCacheBG {
	if bg == nil {
		return nil
	}
	out := &overlayCacheBG{
		Kind:    strings.TrimSpace(bg.Kind),
		Color:   append([]float64(nil), bg.Color...),
		Fit:     strings.TrimSpace(bg.Fit),
		Opacity: bg.Opacity,
		Loop:    bg.Loop,
		Style:   canonicalJSONString(bg.Style),
	}
	for _, ref := range bg.AssetRefs {
		sha := strings.ToLower(strings.TrimSpace(ref.SHA256))
		if sha == "" {
			continue
		}
		out.Assets = append(out.Assets, sha)
	}
	return out
}

// canonicalJSONString marshals a value deterministically (encoding/json sorts
// map keys) and returns "" for nil/empty values so a `{}` and an absent map
// hash identically.
func canonicalJSONString(value any) string {
	if value == nil {
		return ""
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	if string(raw) == "{}" || string(raw) == "null" || string(raw) == "[]" {
		return ""
	}
	return string(raw)
}

// validCachedOverlayArtifact is the gate every cache hit crosses before it can
// be returned as a completed render. A locator without a content address, a
// non-http URL or a non-positive size is not certifiable and is treated as a
// miss (and invalidated by the caller).
func validCachedOverlayArtifact(artifact *contract.RenderArtifact) bool {
	if artifact == nil {
		return false
	}
	sha := strings.ToLower(strings.TrimSpace(artifact.SHA256))
	if len(sha) != 64 || !digest.IsCanonicalSHA256(sha) {
		return false
	}
	if artifact.SizeBytes <= 0 {
		return false
	}
	url := strings.TrimSpace(artifact.URL)
	return strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "https://")
}

// renderCacheEpochValue resolves the epoch this enqueuer stamps on its keys.
func (e *QueueRenderEnqueuer) renderCacheEpochValue() string {
	if e != nil && strings.TrimSpace(e.renderCacheEpoch) != "" {
		return strings.TrimSpace(e.renderCacheEpoch)
	}
	return OverlayRenderCacheEpoch()
}

type overlayRenderCacheTiming struct {
	lookup  time.Duration
	probe   time.Duration
	store   time.Duration
	outcome string
}

func applyOverlayRenderCacheTiming(wait *RenderCompletionMetrics, timing overlayRenderCacheTiming) {
	if wait == nil {
		return
	}
	wait.CacheLookup = timing.lookup
	wait.CacheProbe = timing.probe
	wait.CacheStore = timing.store
	wait.CacheOutcome = timing.outcome
}

func (e *QueueRenderEnqueuer) lookupOverlayRenderCacheTimed(ctx context.Context, key OverlayRenderCacheKey) (*contract.RenderArtifact, bool, overlayRenderCacheTiming) {
	timing := overlayRenderCacheTiming{outcome: "miss"}
	if e == nil || e.renderCache == nil || !OverlayRenderCacheEnabled() {
		timing.outcome = "disabled"
		return nil, false, timing
	}
	lookupStarted := time.Now()
	artifact, hit, err := e.renderCache.Lookup(ctx, key)
	timing.lookup = time.Since(lookupStarted)
	if err != nil {
		timing.outcome = "lookup_error"
		observability.OverlayRenderCacheTotal.WithLabelValues("lookup_error").Inc()
		return nil, false, timing
	}
	if !hit {
		timing.outcome = "miss"
		observability.OverlayRenderCacheTotal.WithLabelValues("miss").Inc()
		return nil, false, timing
	}
	if !validCachedOverlayArtifact(artifact) {
		timing.outcome = "invalid"
		observability.OverlayRenderCacheTotal.WithLabelValues("invalid").Inc()
		e.invalidateOverlayRenderCache(ctx, key, "cached locator failed certification")
		return nil, false, timing
	}
	if !overlayArtifactMatchesLane(artifact, OverlayRenderCacheBitstreamLane()) {
		timing.outcome = "invalid"
		observability.OverlayRenderCacheTotal.WithLabelValues("invalid").Inc()
		e.invalidateOverlayRenderCache(ctx, key, "cached extradata lane mismatch")
		return nil, false, timing
	}
	if e.renderCacheProber != nil {
		probeStarted := time.Now()
		present, probeErr := e.renderCacheProber.Present(ctx, *artifact)
		timing.probe = time.Since(probeStarted)
		if probeErr != nil {
			timing.outcome = "probe_error"
			// A probing outage must not turn a valid render into a failure:
			// fall through to a normal render, which will overwrite the row.
			observability.OverlayRenderCacheTotal.WithLabelValues("probe_error").Inc()
			return nil, false, timing
		}
		if !present {
			timing.outcome = "invalid"
			observability.OverlayRenderCacheTotal.WithLabelValues("invalid").Inc()
			e.invalidateOverlayRenderCache(ctx, key, "cached artifact is no longer in the object store")
			return nil, false, timing
		}
	}
	artifact = sanitizeCachedOverlayArtifact(artifact)
	timing.outcome = "hit"
	observability.OverlayRenderCacheTotal.WithLabelValues("hit").Inc()
	return artifact, true, timing
}

func (e *QueueRenderEnqueuer) storeOverlayRenderCacheTimed(ctx context.Context, key OverlayRenderCacheKey, artifact *contract.RenderArtifact) (time.Duration, string) {
	started := time.Now()
	if e == nil || e.renderCache == nil || !OverlayRenderCacheEnabled() || !validCachedOverlayArtifact(artifact) {
		return time.Since(started), "skipped"
	}
	if !overlayArtifactMatchesLane(artifact, OverlayRenderCacheBitstreamLane()) {
		observability.OverlayRenderCacheTotal.WithLabelValues("store_lane_mismatch").Inc()
		return time.Since(started), "skipped_lane_mismatch"
	}
	if err := e.renderCache.Store(ctx, key, *artifact); err != nil {
		observability.OverlayRenderCacheTotal.WithLabelValues("store_error").Inc()
		return time.Since(started), "store_error"
	}
	observability.OverlayRenderCacheTotal.WithLabelValues("store").Inc()
	return time.Since(started), "stored"
}

func (e *QueueRenderEnqueuer) invalidateOverlayRenderCache(ctx context.Context, key OverlayRenderCacheKey, reason string) {
	if e == nil || e.renderCache == nil {
		return
	}
	if err := e.renderCache.Invalidate(ctx, key, reason); err != nil {
		observability.OverlayRenderCacheTotal.WithLabelValues("invalidate_error").Inc()
		return
	}
	observability.OverlayRenderCacheTotal.WithLabelValues("invalidate").Inc()
}

// sanitizeCachedOverlayArtifact strips worker phase timings and the producing
// job identity from a reused artifact. Those measurements belong to the run
// that produced the bytes; recording them again would attribute another run's
// render service to this one.
func sanitizeCachedOverlayArtifact(artifact *contract.RenderArtifact) *contract.RenderArtifact {
	if artifact == nil {
		return nil
	}
	clean := *artifact
	clean.ID = ""
	clean.MaterializeMS = 0
	clean.PlanMS = 0
	clean.RenderMS = 0
	clean.EncodeMS = 0
	clean.ProbeMS = 0
	clean.HashMS = 0
	clean.UploadMS = 0
	clean.DrivePublishMS = 0
	return &clean
}
