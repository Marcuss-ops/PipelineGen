package renderqueue

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"

	capoverlay "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	infraoverlays "github.com/Marcuss-ops/PipelineGen/internal/platform/overlays"
)

const mapRunStyleSlot = "run"

func NewDynamicMapGPUAdmission() (DynamicMapGPUAdmission, error) {
	gate, _, _, err := infraoverlays.NewConfiguredGPUGate()
	return gate, err
}

func (e *QueueRenderEnqueuer) renderDynamicMapVideo(ctx context.Context, plan capmodel.OverlayPlan) (string, error) {
	if e == nil {
		return "", fmt.Errorf("dynamic map renderer enqueuer is nil")
	}
	return renderDynamicMapVideoWithGate(ctx, plan, e.mapGPUGate, e.mapVideoCacheDir)
}

// dynamicMapSamplerForProfile names the map sampler for one render. The
// native vector plate sampler remains CPU-based; NVENC independently encodes
// those frames on GPU.
func dynamicMapSamplerForProfile(profile capoverlay.MapEncodeProfile) string {
	return "cpu"
}

func mapRenderRequiresGPU(profile capoverlay.MapEncodeProfile, sampler, composition string) bool {
	return profile.ExpectGPU || sampler != "cpu" || strings.HasPrefix(composition, "ed_")
}

type dynamicMapVideoIdentityManifest struct {
	SHA256    string `json:"sha256"`
	SizeBytes int64  `json:"size_bytes"`
}

func dynamicMapVideoIdentity(path string) (string, int64, error) {
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(path), "map.video.identity.json"))
	if err != nil {
		return "", 0, fmt.Errorf("read preverified dynamic map identity: %w", err)
	}
	var identity dynamicMapVideoIdentityManifest
	if err := json.Unmarshal(raw, &identity); err != nil {
		return "", 0, fmt.Errorf("decode preverified dynamic map identity: %w", err)
	}
	if len(identity.SHA256) != 64 || identity.SizeBytes <= 0 || strings.TrimSpace(identity.SHA256) != strings.ToLower(identity.SHA256) {
		return "", 0, fmt.Errorf("preverified dynamic map identity is incomplete or non-canonical")
	}
	for _, ch := range identity.SHA256 {
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f')) {
			return "", 0, fmt.Errorf("preverified dynamic map identity has an invalid SHA-256 digest")
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", 0, fmt.Errorf("stat preverified dynamic map video: %w", err)
	}
	if info.Size() != identity.SizeBytes {
		return "", 0, fmt.Errorf("preverified dynamic map video size changed: got=%d want=%d", info.Size(), identity.SizeBytes)
	}
	return identity.SHA256, identity.SizeBytes, nil
}

// projectMapRendererPhases projects the dynamic-map renderer's OWN measured
// phases from the chronon.dynamic-map-telemetry.v1 summary onto the run bound
// to ctx as canonical operations under kernobs.StageOverlayRender (prefetch ← tile
// prefetch, prepare ← plate prepare, encode ← render+encode wall). The
// renderer measured these phases and reported them in its summary; the kernel
// records the owner-reported durations and never re-times the boundary. Until
// this projection existed the map item cost (42–90 s/item on the golden case)
// landed entirely in the unmeasured residual of the overlay stage. A phase
// the summary did not measure (non-positive) is skipped — never a fake zero.
// Units are normalized to milliseconds: the summary carries prefetch and
// prepare in ms and the encode wall in seconds.
func projectMapRendererPhases(ctx context.Context, tilePrefetchMS, platePrepareMS, renderEncodeWallS float64) {
	record := func(op kernobs.OperationName, ms float64) {
		if ms <= 0 {
			return
		}
		kernobs.RecordOperation(ctx, kernobs.OperationInfo{
			Stage:     kernobs.StageOverlayRender,
			Component: kernobs.ComponentChronon,
			Operation: op,
		}, int64(ms+0.5))
	}
	record(kernobs.OperationPrefetch, tilePrefetchMS)
	record(kernobs.OperationPrepare, platePrepareMS)
	record(kernobs.OperationEncode, renderEncodeWallS*1000)
}

// PreMaterializeDynamicMapVideo renders the dynamic map video of EVERY map
// item in the plan into the durable cache WITHOUT submitting anything to the
// render queue (TICKET-OVERLAY-THROUGHPUT: «le mappe vanno pre-materializzate
// fuori dal percorso di sottomissione (stessa direzione di P3, ma sul
// prepare)»). The submission path (enqueueChrononPlan's background fold)
// consumes the cache entry, so its boundary stays thin and the map prepare is
// attributable to the prepare phase. Concurrent callers for the same map
// share one render (joinDynamicMapVideoRender): an item whose prepare is
// still running joins it instead of launching a second Chronon map render.
//
// Identity rule: a single-map plan is prepared under the exact plan identity
// its fold resolves; a multi-map plan (or a map beside other items) is
// prepared per map under the exact single-item child identity the per-item
// route folds (separateOverlayItemPlan), so every prepared cache key is a key
// the submission consumes — one Chronon map render per map whatever the
// plan's shape. The render workspace is released here once the durable cache
// entry is stored: the cache entry is the only deliverable (each fold
// materializes its own private workspace from the cache).
func (e *QueueRenderEnqueuer) PreMaterializeDynamicMapVideo(ctx context.Context, plan capmodel.OverlayPlan) error {
	if e == nil {
		return fmt.Errorf("queue render enqueuer is not configured")
	}
	// The SAME normalization the submission's fold applies, so both sides
	// resolve the same durable cache key.
	semanticPlan, decisions, err := normalizeDynamicMapFoldPlan(plan)
	if err != nil {
		return err
	}
	if len(decisions) == 0 {
		return nil
	}
	if len(semanticPlan.Items) == 1 && len(decisions) == 1 {
		return e.preMaterializeMapUnit(ctx, semanticPlan, decisions)
	}
	for index, item := range plan.Items {
		if item.Map == nil {
			continue
		}
		child, _, err := separateOverlayItemPlan(plan, item, index)
		if err != nil {
			return fmt.Errorf("prepare overlay map item %q: %w", item.ID, err)
		}
		childPlan, childDecisions, err := normalizeDynamicMapFoldPlan(child)
		if err != nil {
			return fmt.Errorf("prepare overlay map item %q: %w", item.ID, err)
		}
		if err := e.preMaterializeMapUnit(ctx, childPlan, childDecisions); err != nil {
			return fmt.Errorf("prepare overlay map item %q: %w", item.ID, err)
		}
	}
	return nil
}

// preMaterializeMapUnit prepares ONE single-map unit (already normalized)
// into the durable cache and releases its render workspace. A native-backend
// map renders on the worker and has no cache entry to prepare.
func (e *QueueRenderEnqueuer) preMaterializeMapUnit(ctx context.Context, semanticPlan capmodel.OverlayPlan, decisions []planMapBackend) error {
	pythonMaps := 0
	for _, decision := range decisions {
		if decision.backend == capoverlay.MapBackendDynamic {
			pythonMaps++
		}
	}
	if pythonMaps != 1 {
		return nil
	}
	path, err := e.renderDynamicMapVideo(ctx, semanticPlan)
	if err != nil {
		return err
	}
	// Workspace ownership: this prepare owns the workspace it received and
	// releases it after the durable cache entry is stored (the store completes
	// before the render returns). The fold later materializes its own private
	// workspace from the cache, so nothing reads this one again.
	_ = os.RemoveAll(filepath.Dir(path))
	return nil
}

// renderDynamicMapVideoWithGate de-duplicates concurrent renders of the same
// map video around RenderDynamicMapVideoOnce (the render body).
func renderDynamicMapVideoWithGate(ctx context.Context, plan capmodel.OverlayPlan, gate DynamicMapGPUAdmission, cacheDirs ...string) (string, error) {
	return joinDynamicMapVideoRender(ctx, plan, func() (string, error) {
		return RenderDynamicMapVideoOnce(ctx, plan, gate, cacheDirs...)
	})
}

// resolveMapBasemap maps the runtime map_type through the shared map registry
// and the single native renderer's certified basemap subset
// (capoverlay.NativeMapBasemaps). The retired Python renderer fetched Esri
// raster tiles; the native renderer draws the editorial vector basemap only,
// so a raster style fails closed by name (never a silent style swap) and
// "random" draws from the servable subset. The registry vocabulary stays
// cross-repo canonical; servability is decided here, at execution.
func resolveMapBasemap(mapType, seed, slot string, requestedPools ...[]string) (string, error) {
	servable := capoverlay.NativeMapBasemaps()
	pool := capoverlay.NativeMapBasemapPool()
	if len(requestedPools) > 0 && len(requestedPools[0]) > 0 {
		pool = append([]string(nil), requestedPools[0]...)
	}
	// Empty means "no map_type requested": the registry's default is an Esri
	// raster style (cross-repo canonical, unchanged), which the native renderer
	// does not draw — so the empty request takes the servable draw, exactly
	// like "random". applyMapPresentationToItems always writes the concrete
	// default; this branch covers hand-built plans.
	if strings.TrimSpace(mapType) == "" || strings.EqualFold(strings.TrimSpace(mapType), "random") {
		selected := deterministicMapStyle(seed, "map_basemap", slot, pool)
		if selected == "" {
			return "", fmt.Errorf("no certified map basemap available")
		}
		return selected, nil
	}
	id, ok := capoverlay.AnimationMapTypeBasemap(mapType)
	if !ok {
		return "", fmt.Errorf("unsupported runtime map_type %q", mapType)
	}
	if !servable[id] {
		return "", fmt.Errorf("basemap %q (map_type %q) is not available in the native map renderer: declare classic/chronon_editorial, modern_map_1/esri_topo, or satellite/esri_sat", id, mapType)
	}
	if !containsMapStyle(pool, id) {
		return "", fmt.Errorf("basemap %q (map_type %q) is not in map_presentation.style_pool", id, mapType)
	}
	return id, nil
}

func containsMapStyle(pool []string, id string) bool {
	for _, candidate := range pool {
		if candidate == id {
			return true
		}
	}
	return false
}

// resolveMapAnimation resolves ONE runtime map animation. An explicit
// certified id wins verbatim (one choice per runtime, applied to every map
// item by applyMapPresentationToItems). Empty/random samples the restrained
// random pool deterministically so replays stay byte-identical. Certified
// holds every id the Python renderer accepts; randomPool is the subset the
// sampler may pick when the caller chose nothing.
func resolveMapAnimation(requested, seed, slot, channel string, certified, randomPool []string) (string, error) {
	requested = strings.TrimSpace(requested)
	if channel == "map_label" && len(certified) == 0 {
		if requested == "" || strings.EqualFold(requested, "random") || requested == "none" {
			return "none", nil
		}
		return "", fmt.Errorf("unsupported runtime %s %q", channel, requested)
	}
	if requested == "" || strings.EqualFold(requested, "random") {
		if len(randomPool) == 0 {
			randomPool = certified
		}
		selected := deterministicMapStyle(seed, channel, slot, randomPool)
		if selected == "" {
			return "", fmt.Errorf("no certified map animation available for %s", channel)
		}
		return selected, nil
	}
	for _, candidate := range certified {
		if requested == candidate {
			return requested, nil
		}
	}
	return "", fmt.Errorf("unsupported runtime %s %q", channel, requested)
}

func dynamicMapTypography(params map[string]any) map[string]any {
	// Canonical job visual config wins over map-local defaults: family, fill
	// and editorial style come from the job so maps match phrases/captions.
	// Map-local geometry (size, placement, glow) may still differ; only the
	// typeface identity and palette are unified. Overrides via item params or
	// job_style are explicit; hardcoded values are the last-resort fallback.
	baseFamily, baseFill := "bricolage_grotesque", "#F8F5EA"
	if job, ok := params["job_style"].(map[string]any); ok {
		if v, ok := job["font_family"].(string); ok && v != "" {
			baseFamily = v
		}
		if v, ok := job["fill"].(string); ok && v != "" {
			baseFill = v
		}
		if v, ok := job["font_color"].(string); ok && v != "" {
			baseFill = v
		}
	}
	if v, ok := params["job_font_family"].(string); ok && v != "" {
		baseFamily = v
	}
	if v, ok := params["job_fill"].(string); ok && v != "" {
		baseFill = v
	}
	style := map[string]any{
		"font_family": baseFamily, "font_size_px": 92.0,
		"fill": baseFill, "stroke_size": 2.0,
		"shadow_color": "#000000", "shadow_opacity": 0.7,
		"shadow_blur_px": 14.0, "shadow_offset_x_px": 0.0,
		"shadow_offset_y_px": 4.0, "glow_size": 10.0,
		"glow_intensity": 0.4, "glow_color": "#FFFFFF",
	}
	for _, key := range []string{"font_family", "font_size_px", "stroke_size", "shadow_opacity",
		"shadow_blur_px", "shadow_offset_x_px", "shadow_offset_y_px", "glow_size"} {
		if value, ok := params[key]; ok {
			style[key] = value
		}
	}
	if nested, ok := params["style"].(map[string]any); ok {
		if fill, ok := nested["fill"].(string); ok && strings.TrimSpace(fill) != "" {
			style["fill"] = fill
		}
		if shadow, ok := nested["shadow"].(map[string]any); ok {
			if color, ok := shadow["color"].(string); ok && color != "" {
				style["shadow_color"] = color
			}
		}
	}
	return style
}

// boundedMapRenderOutput caps retained child-process logs while keeping the
// most recent diagnostics. The machine-readable summary is written separately.
type boundedMapRenderOutput struct {
	mu   sync.Mutex
	data []byte
}

func (b *boundedMapRenderOutput) Write(p []byte) (int, error) {
	const maxBytes = 64 * 1024
	b.mu.Lock()
	defer b.mu.Unlock()
	b.data = append(b.data, p...)
	if len(b.data) > maxBytes {
		b.data = append([]byte(nil), b.data[len(b.data)-maxBytes:]...)
	}
	return len(p), nil
}

func (b *boundedMapRenderOutput) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.data)
}

// mapLevelCameraZooms maps the four cartographic levels onto the camera
// envelope used by the native tile pyramid. The values are deliberately
// distinct at 1920x1080: a continent view spans thousands of km, a municipality
// view a few km around the pins.
func mapLevelCameraZooms(level string) (float64, float64, bool) {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "continent":
		return 5.0, 5.4, true
	case "country":
		return 6.2, 6.8, true
	case "region":
		// The native tile/NVENC path has an availability ceiling at z8.0:
		// above it the multi-tile prefetch can stall. The region envelope is
		// deliberately capped there.
		return 7.4, 8.0, true
	case "municipality":
		return 10.0, 11.2, true
	default:
		return 0, 0, false
	}
}

var mapCameraAnimations = capoverlay.AnimationRandomCandidates("map.camera")

// mapCameraAnimationsCertified lists every camera id the Python renderer
// accepts, including explicit-only choices. resolveMapAnimation validates
// against this list; the random sampler draws from mapCameraAnimations.
func mapCameraAnimationsCertified() []string {
	return capoverlay.AnimationCandidates("map.camera")
}

// secondsUS renders a microsecond position as seconds for the report detail:
// operators read the report against the spoken script, not in raw µs.
func secondsUS(us int64) float64 {
	return float64(us) / 1_000_000
}

// decisionReport records every decision behind one map render: the resolved
// presentation, the grounded places with their spoken schedule, the declared
// degradations and the backend that will draw it. It fails closed when the
// item's backend cannot be resolved, before any render work is paid for.
func (p mapRenderPresentation) decisionReport(plan capmodel.OverlayPlan, seed string) (*capoverlay.MapDecisionReport, error) {
	item := plan.Items[0]
	report := capoverlay.NewMapDecisionReport(plan.PlanID, item.ID, seed)
	report.Requested = p.Requested
	report.Composition = p.Composition
	report.CompositionFamily = string(mapCompositionFamily(p.Composition))
	report.Fallback = p.Fallback
	report.CameraAnimation = p.Camera
	report.LabelAnimation = p.Label
	report.Basemap = p.Basemap
	report.MapGroup = p.Group
	report.Strategy = p.Strategy
	if backend, backendReason, backendErr := capoverlay.ResolveMapItemBackend(item); backendErr == nil {
		report.Backend = string(backend)
		report.BackendReason = backendReason
	} else {
		return nil, backendErr
	}
	for _, pin := range item.Map.Pins {
		place := capoverlay.MapDecisionPlace{
			EntityID: pin.ID, Label: pin.Label, Scope: pin.Scope,
			Latitude: pin.Latitude, Longitude: pin.Longitude,
			Geocoded: true, State: "eligible",
		}
		for _, entry := range p.PinTiming {
			if entryID, _ := entry["id"].(string); entryID == pin.ID {
				place.StartUS = int64(capoverlay.MustFloat(entry["start_s"]) * 1_000_000)
				place.DurationUS = int64(capoverlay.MustFloat(entry["duration_s"]) * 1_000_000)
			}
		}
		if place.DurationUS == 0 {
			report.AddExclusion("no_spoken_timing", "pin "+pin.ID+" has no grounded occurrence timing; the camera cannot follow it")
		} else {
			place.State = "scheduled"
		}
		report.Places = append(report.Places, place)
	}
	if p.Fallback != "" {
		report.AddExclusion("declared_fallback", p.Fallback)
	}
	// Declared degradations of the base flyover presentation: each one is
	// recorded here and its wire field is sent in the certified-closed value —
	// never a field the renderer would silently ignore or approximate.
	// Per-pin spoken activation is ported for the compositions that draw every
	// pin (base flyover, city_network_expansion). A composition that drives its
	// own waypoint timing, or draws a single place, cannot apply it — that
	// limitation is declared per map instead of being claimed globally.
	if len(p.PinTiming) > 0 && !pinTimingHonored(p.Composition) {
		report.AddExclusion("per_pin_timing_not_ported", fmt.Sprintf("per-pin spoken timing declined: composition %q does not apply the per-pin schedule on this host (enable %s with a ported renderer)", p.Composition, PinTimingEnableEnv))
	}
	if item.Map.AreaGlowRadiusKM > 0 && !capoverlay.MapCompositionDrawsAreaGlow(p.Composition) {
		report.AddExclusion("area_glow_not_ported", fmt.Sprintf("area glow ring of %.1f km declined: the selected composition %q does not draw the ring (area_glow_pulse is the ported glow composition)", item.Map.AreaGlowRadiusKM, p.Composition))
	}
	// The declared pin accent is drawn by the compositions that read it (base
	// flyover, city_network_expansion). A composition with a fixed palette
	// ignores it, and that is declared per map instead of claimed globally.
	if hasPinAccent(item.Map.Pins) && !capoverlay.MapCompositionHonoursPinAccent(p.Composition) {
		report.AddExclusion("pin_presentation_simplified", fmt.Sprintf("pin accent color declined: composition %q renders its own fixed palette instead of the declared pin accent", p.Composition))
	}
	// A place the script named but the map window does not cover is explained
	// here: the planner decided the window, the renderer can only draw the pins
	// inside it, and a report that listed only the surviving pins would make the
	// omission look like the script never mentioned the place.
	if window, ok := capoverlay.ParseMapPlaceExclusions(item.Params); ok {
		for _, place := range window.Places {
			report.AddExclusion(capoverlay.MapExclusionOutsideWindow, fmt.Sprintf("place %q (entity %s) spoken at %.3f–%.3fs lies outside this map's window %.3f–%.3fs", place.Label, place.EntityID, secondsUS(place.StartUS), secondsUS(place.EndUS), secondsUS(window.StartUS), secondsUS(window.EndUS)))
		}
	}
	return report, nil
}

// ── render_queue_map_profile.go (merged to respect the package file cap) ──

// dynamicMapEncodeProfile keeps final-job map videos on the exact AVC
// configuration accepted by the packet-copy assembler. NVENC is still the
// production profile for non-final map previews, but its SPS/PPS differs from
// the canonical assembly avcC even when the visible H.264 profile and geometry
// match.
func dynamicMapEncodeProfile(plan capmodel.OverlayPlan, configured string) (capoverlay.MapEncodeProfile, error) {
	for _, item := range plan.Items {
		if animation, _ := item.Params["map_animation"].(string); strings.HasPrefix(strings.TrimSpace(animation), "editorial_") {
			// EditorialMapPack encodes through its native libx264/veryfast path.
			return capoverlay.ResolveMapEncodeProfile(capoverlay.MapCPUCodec)
		}
	}
	if strings.EqualFold(strings.TrimSpace(plan.OutputProfileID), kernelmedia.OverlayVideoOnlyProfileID) {
		return capoverlay.ResolveMapEncodeProfile(capoverlay.MapCPUCodec)
	}
	return capoverlay.ResolveMapEncodeProfile(configured)
}
