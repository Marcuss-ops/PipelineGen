// Package scriptgeneration — map_plan_e2e_test.go certifies the whole
// production path for one grounded place: annotations → per-scene candidate →
// certified plate → budgeted map overlay item inside a sealed OverlayPlan, and
// the fail-closed counterpart (no plates wired ⇒ no map).
package scriptgeneration

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"

	"github.com/stretchr/testify/require"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	capabilityentities "github.com/Marcuss-ops/PipelineGen/internal/capabilities/entities"
	capabilityoverlay "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/geodesy"
	overlayplan "github.com/Marcuss-ops/PipelineGen/internal/kernel/overlayplan"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

var (
	newOrleansLat = 29.9511
	newOrleansLon = -90.0715
)

// newOrleansPlate builds a certified plate exactly the size of the golden
// canvas and centred on the grounded place, backed by a real PNG on disk.
func newOrleansPlate(t *testing.T) capabilityoverlay.MapPlate {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, GoldenOverlayCanvas.Width, GoldenOverlayCanvas.Height))
	img.Set(0, 0, color.RGBA{R: 1, G: 2, B: 3, A: 255})
	require.NoError(t, png.Encode(&buf, img))
	path := filepath.Join(t.TempDir(), "plate-new-orleans.png")
	require.NoError(t, os.WriteFile(path, buf.Bytes(), 0o600))

	return capabilityoverlay.MapPlate{
		ID:          "plate-new-orleans",
		License:     "operator-supplied",
		Attribution: "© OpenStreetMap contributors",
		Center:      capmodel.MapCenter{Latitude: newOrleansLat, Longitude: newOrleansLon},
		Zoom:        10,
		Width:       GoldenOverlayCanvas.Width,
		Height:      GoldenOverlayCanvas.Height,
		Window:      geodesy.CenteredOn(newOrleansLat, newOrleansLon, 10, GoldenOverlayCanvas.Width, GoldenOverlayCanvas.Height),
		Asset: capmodel.OverlayAssetRef{
			AssetID: "plate-new-orleans", SHA256: digest.SHA256Bytes(buf.Bytes()),
			MediaType: "image/png", LocalPath: path,
		},
	}
}

// plateStub resolves through the certified window, like the manifest-backed
// composition-root adapter does.
type plateStub struct{ plates []capabilityoverlay.MapPlate }

// passthroughOverlayPlanCompiler keeps these producer tests focused on map
// projection and sealing. BrainRust owns all plan decisions in production;
// protocol and timing behavior are covered at the rustexec adapter boundary.
type passthroughOverlayPlanCompiler struct{}

// CompileOverlayPlanV2 is the test-only v2 seam for runner orchestration tests.
// It returns a deterministic valid plan shaped from the request, so those tests
// exercise the mandatory v2 entry point without invoking the legacy ports.
func (passthroughOverlayPlanCompiler) CompileOverlayPlanV2(_ context.Context, payload json.RawMessage) (*capmodel.OverlayPlan, error) {
	var request overlayplan.V2Request
	if err := json.Unmarshal(payload, &request); err != nil {
		return nil, err
	}
	plan := &capmodel.OverlayPlan{
		SchemaVersion: capmodel.SchemaVersionPlan,
		PlanID:        request.Plan.PlanID,
		VideoID:       request.Plan.VideoID,
		ProjectID:     request.Plan.ProjectID,
		Language:      request.Language,
		Width:         request.Plan.Width,
		Height:        request.Plan.Height,
		FPSNum:        request.Plan.FPSNum,
		FPSDen:        request.Plan.FPSDen,
		TimedScenes:   len(request.Scenes),
	}
	for _, scene := range request.Scenes {
		if scene.DurationUS <= 0 {
			continue
		}
		startUS := scene.TimelineStartUS
		durationUS := scene.DurationUS
		if durationUS > 1_000_000 {
			durationUS = 1_000_000
		}
		endMS := (startUS + durationUS + 999) / 1000
		plan.Items = append(plan.Items, capmodel.OverlayItem{
			ID: scene.ID + "-test-phrase", SceneID: scene.ID, Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE",
			PresetID: "phrase_default",
			Text:     scene.Text, StartMs: startUS / 1000, EndMs: endMS, StartUS: startUS, DurationUS: durationUS,
		})
		sceneEndMS := (scene.TimelineStartUS + scene.DurationUS + 999) / 1000
		if sceneEndMS > plan.DurationMS {
			plan.DurationMS = sceneEndMS
		}
	}
	plan.DriveJobID = request.Plan.PlanID
	plan.ResultJobID = request.Plan.PlanID
	for i := range plan.Items {
		plan.Items[i].RenderKey = capmodel.ComputeRenderKey(*plan, plan.Items[i])
	}
	plan.Fingerprint = plan.FingerprintValue()
	plan.Intake = &capmodel.OverlayPlanIntake{Scenes: len(request.Scenes), TimedScenes: len(request.Scenes)}
	return plan, nil
}

func (s plateStub) ResolveFlyover(from, to capmodel.MapCenter, _, _ int) (capabilityoverlay.MapPlate, bool) {
	if len(s.plates) == 0 || len(s.plates[0].LODs) == 0 {
		return capabilityoverlay.MapPlate{}, false
	}
	base := s.plates[0]
	if !base.Window.Contains(from.Latitude, from.Longitude) || !base.Window.Contains(to.Latitude, to.Longitude) {
		return capabilityoverlay.MapPlate{}, false
	}
	for _, lod := range base.LODs {
		if !lod.Window.Contains(from.Latitude, from.Longitude) || !lod.Window.Contains(to.Latitude, to.Longitude) {
			return capabilityoverlay.MapPlate{}, false
		}
	}
	return base, true
}

func newOrleansFlyoverPlates(t *testing.T) []capabilityoverlay.MapPlate {
	t.Helper()
	makePlate := func(id string, zoom, size int) capabilityoverlay.MapPlate {
		var buf bytes.Buffer
		img := image.NewRGBA(image.Rect(0, 0, size, size))
		img.Set(0, 0, color.RGBA{R: 7, G: 11, B: 19, A: 255})
		require.NoError(t, png.Encode(&buf, img))
		path := filepath.Join(t.TempDir(), id+".png")
		require.NoError(t, os.WriteFile(path, buf.Bytes(), 0o600))
		center := capmodel.MapCenter{Latitude: newOrleansLat, Longitude: newOrleansLon}
		return capabilityoverlay.MapPlate{
			ID: id, License: "operator-supplied", Attribution: "© OpenStreetMap contributors",
			Center: center, Zoom: zoom, Width: size, Height: size,
			Window: geodesy.CenteredOn(center.Latitude, center.Longitude, zoom, size, size),
			Asset: capmodel.OverlayAssetRef{
				AssetID: id, SHA256: digest.SHA256Bytes(buf.Bytes()), MediaType: "image/png", LocalPath: path,
			},
		}
	}
	coarse := makePlate("new-orleans-z4", 4, 1024)
	fine := makePlate("new-orleans-z6", 6, 2048)
	coarse.LODs = []capabilityoverlay.MapPlate{fine}
	return []capabilityoverlay.MapPlate{coarse}
}

func (s plateStub) ResolvePlate(latitude, longitude float64) (capabilityoverlay.MapPlate, bool) {
	for _, plate := range s.plates {
		if plate.Window.Contains(latitude, longitude) {
			return plate, true
		}
	}
	return capabilityoverlay.MapPlate{}, false
}

// groundedPlaceResult is a complete three-surface fixture: certified word
// timing, a geocoded GPE annotation, and the entity timeline that grounds the
// occurrence the map is timed by.
func groundedPlaceResult() *GenerateResult {
	occurrence := groundedPlaceOccurrence()
	return &GenerateResult{
		Scenes: []Scene{{
			ID: "scene-0", Index: 0,
			Text: map[Language]string{"en": "We drove into New Orleans today."},
			Voiceover: map[Language]AudioReference{
				"en": {ID: "voiceover-0", Duration: 0.9, Timing: func() *capabilityaudio.SpeechTimingArtifact {
					timing := groundedPlaceTiming()
					return &timing
				}()},
			},
			Annotations: &scriptpkg.SceneAnnotations{
				Version: 1, Language: "en", Status: "completed",
				PrimaryEntities: []scriptpkg.AnnotatedEntity{{
					ID: "e-new-orleans", CanonicalName: "New Orleans", Type: "GPE", Confidence: 0.93,
					Mentions: []scriptpkg.AnnotationSpan{{Text: "New Orleans", StartRune: 17, EndRune: 28}},
					Geo: &scriptpkg.GeoCoordinate{
						Latitude: newOrleansLat, Longitude: newOrleansLon,
						DisplayName: "New Orleans, Louisiana, United States",
					},
				}},
			},
		}},
		SourceLanguage: "en",
		ResolvedScenes: []ResolvedScene{{ID: "scene-0", Index: 0, TimelineStartUS: 0, DurationUS: 900_000}},
		EntityTimeline: &capabilityentities.EntityTimeline{
			Version: capabilityentities.EntityTimelineVersion, Language: "en", DurationUS: 900_000,
			Scenes: []capabilityentities.SceneEntityTimeline{{
				SceneID: "scene-0", SceneIndex: 0, TimelineStartUS: 0,
				Entities: []capabilityentities.EntityOccurrence{occurrence},
			}},
		},
	}
}

// TestCompileOverlayPlanWithPlatesEmitsGroundedMapItem certifies the end-to-end
// map path: one grounded place yields exactly one map item whose pin joins on
// the stable entity id, whose window is the grounded occurrence, and whose
// basemap is the certified local raster with no network reference.
func TestCompileOverlayPlanWithPlatesEmitsGroundedMapItem(t *testing.T) {
	plate := newOrleansPlate(t)
	plan, err := compileMapPlanV2ForTest(t, "grounded_map")
	require.NoError(t, err)
	require.NotNil(t, plan)

	var maps []capmodel.OverlayItem
	for _, item := range plan.Items {
		if item.Kind == "map" {
			maps = append(maps, item)
		}
	}
	require.Len(t, maps, 1, "one grounded place must produce exactly one map item")
	item := maps[0]
	require.Equal(t, "MAP", item.TemplateID)
	require.Equal(t, "scene-0", item.SceneID)
	require.Equal(t, int64(500), item.StartMs, "the map starts when the place is spoken")
	require.Equal(t, int64(900), item.EndMs, "the map ends with the grounded place's spoken window chosen by Rust")
	require.Equal(t, int64(400_000), item.DurationUS, "the map keeps the Rust-selected spoken duration")
	require.NotNil(t, item.Map)
	require.Equal(t, "local", item.Map.Provider)
	require.Equal(t, plate.ID, item.Map.SourceID)
	require.Equal(t, plate.Attribution, item.Map.Attribution)
	require.Equal(t, plate.Zoom, item.Map.Zoom)
	require.Len(t, item.Map.Pins, 1)
	require.Equal(t, capabilityentities.StableEntityID("GPE", "New Orleans"), item.Map.Pins[0].ID)
	require.Equal(t, "New Orleans", item.Map.Pins[0].Label)
	require.InDelta(t, newOrleansLat, item.Map.Pins[0].Latitude, 1e-9)
	require.InDelta(t, newOrleansLon, item.Map.Pins[0].Longitude, 1e-9)

	require.Len(t, item.AssetRefs, 1)
	require.Equal(t, plate.Asset.SHA256, item.AssetRefs[0].SHA256)
	// LocalPath is runtime-only (json:"-"), so the adopted plan must carry it
	// for validation while the URL assertion proves it never became a network ref.
	require.NotEmpty(t, item.AssetRefs[0].LocalPath)
	require.Empty(t, item.AssetRefs[0].URL, "a local plate must never carry a network reference")
	require.Equal(t, 1, countKind(plan.Items, "map"), "one grounded place should produce one map")
	require.LessOrEqual(t, countKind(plan.Items, "map"), capabilityoverlay.MaxMapOverlaysPerRun,
		"the plan must respect the certified run-level map ceiling")
	require.NotEmpty(t, item.RenderKey, "the sealed plan must carry a render key for the map")
}

// TestCompileOverlayPlanWithFlyoverPlatesEmitsNativeCamera certifies the
// grounded producer path from annotations and certified timing through offline
// LOD selection into camera_move. A single place is a stationary fly-to (zoom
// into the geocoded target), not a fabricated route or screen-space coordinate.
func TestCompileOverlayPlanWithShortPhraseSceneKeepsGroundedMap(t *testing.T) {
	plan, err := compileMapPlanV2ForTest(t, "short_phrase_map")
	require.NoError(t, err)
	require.NotNil(t, plan)
	require.Equal(t, 1, countKind(plan.Items, "map"), "short-phrase scenes must preserve grounded map candidates")
	for _, item := range plan.Items {
		if item.Kind == "map" {
			require.NotNil(t, item.Map)
			require.Len(t, item.Map.Pins, 1)
			require.Equal(t, "New Orleans", item.Map.Pins[0].Label)
		}
	}
}

func TestCompileOverlayPlanMapsOnlyRemovesLateEntityCards(t *testing.T) {
	plan, err := compileMapPlanV2ForTest(t, "maps_only")
	require.NoError(t, err)
	require.NotNil(t, plan)
	require.NotEmpty(t, plan.Items)
	for _, item := range plan.Items {
		require.Equal(t, "map", item.Kind, "maps_only must filter entity cards added after the base planner")
		require.NotNil(t, item.Map)
	}
}

func TestCompileOverlayPlanEmitsExplicitShortPhraseScene(t *testing.T) {
	plan, err := compileMapPlanV2ForTest(t, "short_phrase_text")
	require.NoError(t, err)
	require.NotNil(t, plan)
	var phrases []capmodel.OverlayItem
	for _, item := range plan.Items {
		if item.Kind == "text_phrase" {
			phrases = append(phrases, item)
		}
	}
	require.Len(t, phrases, 1)
	require.Equal(t, "We drove into New Orleans today.", phrases[0].Text)
	require.Equal(t, int64(0), phrases[0].StartMs)
	require.Equal(t, int64(900), phrases[0].EndMs)
	require.Equal(t, int64(900_000), phrases[0].DurationUS)
	require.NotEmpty(t, phrases[0].MotionParams, "Rust assigns the whole-scene phrase entrance window")
}

func TestCompileOverlayPlanWithFlyoverPlatesEmitsNativeCamera(t *testing.T) {
	plan, err := compileMapPlanV2ForTest(t, "flyover_camera")
	require.NoError(t, err)
	require.NotNil(t, plan)
	maps := make([]capmodel.OverlayItem, 0, 1)
	for _, item := range plan.Items {
		if item.Kind == "map" {
			maps = append(maps, item)
		}
	}
	require.Len(t, maps, 1)
	item := maps[0]
	require.NotNil(t, item.Map)
	require.NotNil(t, item.Map.CameraMove)
	require.Equal(t, capmodel.MapCenter{Latitude: newOrleansLat, Longitude: newOrleansLon}, item.Map.CameraMove.From)
	require.Equal(t, item.Map.CameraMove.From, item.Map.CameraMove.To)
	require.Equal(t, 4.0, item.Map.CameraMove.StartZoom)
	require.Equal(t, 6.0, item.Map.CameraMove.EndZoom)
	require.Len(t, item.Map.LODs, 2)
	require.Len(t, item.AssetRefs, 2)
	require.Equal(t, item.Map.LODs[0].AssetID, item.AssetRefs[0].AssetID)
	require.Equal(t, item.Map.LODs[1].AssetID, item.AssetRefs[1].AssetID)
	require.Empty(t, item.AssetRefs[0].URL)
	require.Empty(t, item.AssetRefs[1].URL)
	require.NotEmpty(t, item.RenderKey, "the frozen plan must carry the sealed map identity")
}

// TestCompileOverlayPlanWithoutPlatesEmitsNoMap certifies the fail-closed
// default: a deployment with no operator manifest emits no map at all, rather
// than reaching for a tile service or inventing a plate.
func TestCompileOverlayPlanWithoutPlatesEmitsNoMap(t *testing.T) {
	request := mapPlanV2RequestForTest(t, "no_plates")
	// The place contributes nothing else (a GPE card needs a resolved image
	// binding), so the v2 envelope carries no map candidate at all.
	if request.Scenes[0].Annotations != nil {
		require.Empty(t, request.Scenes[0].Annotations.Maps, "no map may be requested without a certified plate")
	}
}

// TestCompileOverlayPlanWithPlatesIgnoresUncoveredPlace certifies that a
// resolver which covers a different geography yields no map for this place.
func TestCompileOverlayPlanWithPlatesIgnoresUncoveredPlace(t *testing.T) {
	request := mapPlanV2RequestForTest(t, "uncovered_plate")
	if request.Scenes[0].Annotations != nil {
		require.Empty(t, request.Scenes[0].Annotations.Maps, "a place outside every certified plate must not become a map")
	}
}

func countKind(items []capmodel.OverlayItem, kind string) int {
	count := 0
	for _, item := range items {
		if item.Kind == kind {
			count++
		}
	}
	return count
}

// TestNativeMapRenderEndToEnd drives the REAL render boundary: one multi-place
// map OverlayPlan through renderDynamicMapVideoOnce against the native map
// renderer (ChrononPlugin/maps_dynamic_map_render). Host-gated exactly like
// the encoder tests: it runs when VELOX_MAP_NATIVE_RENDERER_PATH is
// configured. The subprocess must produce the MP4 and the certified
// chronon.dynamic-map-telemetry.v1 summary the render path validates — a wire
// regression (payload field, encoder profile, sampler, basemap, camera
// anchor) fails HERE instead of in production — and the decision report must
// declare unsupported timing/presentation degradation while the chosen map
// composition stays inside the native renderer's ported subset.
func TestNativeMapRenderEndToEnd(t *testing.T) {
	renderer := strings.TrimSpace(os.Getenv("VELOX_MAP_NATIVE_RENDERER_PATH"))
	if renderer == "" {
		t.Skip("VELOX_MAP_NATIVE_RENDERER_PATH not configured; native map render e2e is host-gated")
	}
	// The per-pin spoken schedule is certified against a renderer that ports it;
	// the producer turns the wire field on with the same flag the deploy uses.
	t.Setenv("VELOX_MAP_PIN_TIMING", "1")
	plan := capmodel.OverlayPlan{
		PlanID: "map-e2e", VideoID: "map-e2e-video", Fingerprint: "map-e2e-fingerprint",
		Width: 1920, Height: 1080, FPSNum: 30, FPSDen: 1, DurationMS: 6000,
		Items: []capmodel.OverlayItem{{
			ID: "map-e2e-item", Kind: "map",
			StartMs: 0, EndMs: 6000, StartUS: 0, DurationUS: 6_000_000,
			Map: &capmodel.MapOverlay{
				Pins: []capmodel.MapOverlayPin{
					{ID: "city:rome", Label: "Rome", Latitude: 41.9028, Longitude: 12.4964, Color: "#FF3B30"},
					{ID: "city:naples", Label: "Naples", Latitude: 40.8518, Longitude: 14.2681},
				},
				AreaGlowRadiusKM: 5,
			},
			Params: map[string]any{
				"map_type":           "chronon_editorial",
				"map_group_strategy": "multi_pin",
				"map_pin_timing": map[string]map[string]any{
					"city:rome":   {"start_us": int64(0), "duration_us": int64(2_500_000)},
					"city:naples": {"start_us": int64(3_000_000), "duration_us": int64(2_500_000)},
				},
			},
		}},
	}
	// The production gate is a shared flock; this test exercises the renderer
	// boundary, so it uses the always-granting double (the admission path has
	// its own cache/gate tests). Passing nil here can never reach the renderer:
	// that was a latent defect in this host-gated e2e.
	path, err := renderDynamicMapVideoOnce(context.Background(), plan, &fakeDynamicMapGPUGate{}, t.TempDir())
	require.NoError(t, err, "the native renderer must execute the realtime wire contract")
	require.FileExists(t, path)
	// The artifact identity is the parity anchor for repeated runs: the same
	// plan rendered twice (cache warm on the second) must produce the same
	// bytes, so a cache hit can never silently change the picture.
	firstHash, firstSize, err := digest.SHA256File(path)
	require.NoError(t, err)
	t.Logf("native map e2e artifact sha256=%s bytes=%d", firstHash, firstSize)
	// VELOX_MAP_E2E_ARTIFACT_DIR keeps the rendered MP4 so an audit can compare
	// the picture produced by two renderer builds (e.g. before and after a
	// tile-cache change) instead of trusting the digest alone.
	if dir := strings.TrimSpace(os.Getenv("VELOX_MAP_E2E_ARTIFACT_DIR")); dir != "" {
		require.NoError(t, os.MkdirAll(dir, 0o755))
		kept := filepath.Join(dir, "map-e2e.mp4")
		data, readErr := os.ReadFile(path)
		require.NoError(t, readErr)
		require.NoError(t, os.WriteFile(kept, data, 0o644))
		t.Logf("native map e2e artifact kept at %s", kept)
	}

	reportPath := filepath.Join(filepath.Dir(path), "map-e2e-item.map-decision.json")
	require.FileExists(t, reportPath)
	raw, err := os.ReadFile(reportPath)
	require.NoError(t, err)
	var report struct {
		Schema        string `json:"schema"`
		Backend       string `json:"backend"`
		BackendReason string `json:"backend_reason"`
		Basemap       string `json:"basemap"`
		Composition   string `json:"composition"`
		Places        []struct {
			EntityID  string `json:"entity_id"`
			State     string `json:"state"`
			Presented bool   `json:"presented"`
		} `json:"places"`
		Exclusions []struct {
			Reason string `json:"reason"`
			Detail string `json:"detail"`
		} `json:"exclusions"`
	}
	require.NoError(t, json.Unmarshal(raw, &report))
	require.Equal(t, "pipelinegen.map-decision.v1", report.Schema)
	require.Equal(t, "dynamic", report.Backend, "the native renderer executes the dynamic backend")
	require.Contains(t, report.BackendReason, "capabilities cover all map render requirements",
		"per-pin spoken timing is ported: the backend must not decline it any more")
	require.Equal(t, "chronon_editorial", report.Basemap)
	require.Contains(t, capabilityoverlay.PortedMapCompositions(), report.Composition,
		"the selected documentary composition must be drawn by the native renderer")
	// A finished process is not a correct map. For a two-place item only a
	// composition whose renderer branch iterates every pin can draw both;
	// every single-place branch calls pins.front() and would silently drop
	// the second place. This is the assertion that catches it.
	require.True(t, capabilityoverlay.MapCompositionDrawsAllPins(report.Composition),
		"composition %q draws a single place; it must never be selected for a 2-pin map", report.Composition)
	require.Len(t, report.Places, 2)
	for _, place := range report.Places {
		require.Equal(t, "rendered", place.State, "place %s", place.EntityID)
		require.True(t, place.Presented, "place %s", place.EntityID)
	}
	declared := map[string]string{}
	for _, exclusion := range report.Exclusions {
		declared[exclusion.Reason] = exclusion.Detail
	}
	// The declared pin accent is drawn by the compositions that read it. The
	// certified default path must not declare the degradation any more; a
	// composition with its own fixed palette must still declare it honestly.
	if capabilityoverlay.MapCompositionHonoursPinAccent(report.Composition) {
		require.Empty(t, declared["pin_presentation_simplified"],
			"composition %q draws the declared accent; it must not be declared degraded, got %v", report.Composition, declared)
	} else {
		require.NotEmpty(t, declared["pin_presentation_simplified"],
			"composition %q ignores the accent; it must declare pin_presentation_simplified, got %v", report.Composition, declared)
	}
	// Per-pin spoken timing IS ported for a composition that draws every pin;
	// a composition that drives its own waypoint timing must declare the
	// limitation instead of silently ignoring the schedule.
	if capabilityoverlay.MapCompositionAppliesPinTiming(report.Composition) {
		require.Empty(t, declared["per_pin_timing_not_ported"],
			"composition %q applies the per-pin schedule; it must not be declared declined", report.Composition)
	} else {
		require.NotEmpty(t, declared["per_pin_timing_not_ported"],
			"composition %q ignores the schedule; it must declare per_pin_timing_not_ported, got %v", report.Composition, declared)
	}
	// Area glow IS ported through area_glow_pulse: when that composition is
	// selected the ring is drawn and must not be declared declined; any other
	// composition must declare it. Requiring the degradation unconditionally
	// certified a gap that no longer exists and hid the real defect below.
	if report.Composition == "area_glow_pulse" {
		require.Empty(t, declared["area_glow_not_ported"],
			"the glow composition draws the ring; it must not be declared declined")
	} else {
		require.NotEmpty(t, declared["area_glow_not_ported"],
			"a composition that does not draw the ring must declare area_glow_not_ported, got %v", declared)
	}
	require.Empty(t, declared["pin_not_drawn_by_composition"],
		"no grounded place may be dropped by the selected composition")

	// Opt-in second render: the same plan, a new process-local raster (cold
	// tile cache) and the same encoder must be byte-identical. Run with
	// VELOX_MAP_E2E_PARITY=1 after a tile-cache change; the default single
	// render keeps the host-gated test at one render of cost.
	if os.Getenv("VELOX_MAP_E2E_PARITY") == "1" {
		second, err := renderDynamicMapVideoOnce(context.Background(), plan, &fakeDynamicMapGPUGate{}, t.TempDir())
		require.NoError(t, err, "the parity render must execute the same wire contract")
		secondHash, secondSize, err := digest.SHA256File(second)
		require.NoError(t, err)
		require.Equal(t, firstSize, secondSize, "two renders of one plan must produce the same artifact size")
		require.Equal(t, firstHash, secondHash, "two renders of one plan must be byte-identical (tile-cache parity)")
		t.Logf("native map e2e parity sha256=%s bytes=%d", secondHash, secondSize)
	}
}

// TestNativeMapRenderCountryRegionCityScopes is the scope-level counterpart:
// one real render carries a country, a region and a city pin, and the decision
// report must present all three. It exercises the same native boundary as the
// production map phase, including the Toscana coordinates that the geocoder
// previously resolved to Venezuela.
func TestNativeMapRenderCountryRegionCityScopes(t *testing.T) {
	renderer := strings.TrimSpace(os.Getenv("VELOX_MAP_NATIVE_RENDERER_PATH"))
	if renderer == "" {
		t.Skip("VELOX_MAP_NATIVE_RENDERER_PATH not configured; native map render e2e is host-gated")
	}
	plan := capmodel.OverlayPlan{
		PlanID: "map-scopes", VideoID: "map-scopes-video", Fingerprint: "map-scopes-fingerprint",
		Width: 1920, Height: 1080, FPSNum: 24, FPSDen: 1, DurationMS: 9000,
		Items: []capmodel.OverlayItem{{
			ID: "map-scopes-item", Kind: "map",
			StartMs: 0, EndMs: 9000, StartUS: 0, DurationUS: 9_000_000,
			Map: &capmodel.MapOverlay{
				Pins: []capmodel.MapOverlayPin{
					{ID: "country:italia", Label: "Italia", Latitude: 42.5048, Longitude: 12.5725, Scope: "country", Color: "#FF3B30"},
					{ID: "region:toscana", Label: "Toscana", Latitude: 43.4586541, Longitude: 11.1389204, Scope: "region"},
					{ID: "city:firenze", Label: "Firenze", Latitude: 43.7697955, Longitude: 11.2556404, Scope: "city"},
				},
				AreaGlowRadiusKM: 5,
			},
			Params: map[string]any{
				"map_type":           "chronon_editorial",
				"map_group_strategy": "multi_pin",
				"map_pin_timing": map[string]map[string]any{
					"country:italia": {"start_us": int64(0), "duration_us": int64(2_500_000)},
					"region:toscana": {"start_us": int64(3_000_000), "duration_us": int64(2_500_000)},
					"city:firenze":   {"start_us": int64(6_000_000), "duration_us": int64(2_500_000)},
				},
			},
		}},
	}
	path, err := renderDynamicMapVideoOnce(context.Background(), plan, &fakeDynamicMapGPUGate{}, t.TempDir())
	require.NoError(t, err, "the native renderer must execute the country/region/city map wire contract")
	require.FileExists(t, path)
	reportPath := filepath.Join(filepath.Dir(path), "map-scopes-item.map-decision.json")
	raw, err := os.ReadFile(reportPath)
	require.NoError(t, err)
	var report struct {
		Schema string `json:"schema"`
		Places []struct {
			EntityID  string `json:"entity_id"`
			Label     string `json:"label"`
			Scope     string `json:"scope"`
			State     string `json:"state"`
			Presented bool   `json:"presented"`
		} `json:"places"`
	}
	require.NoError(t, json.Unmarshal(raw, &report))
	require.Equal(t, "pipelinegen.map-decision.v1", report.Schema)
	require.Len(t, report.Places, 3)
	wantScopes := map[string]string{
		"country:italia": "country",
		"region:toscana": "region",
		"city:firenze":   "city",
	}
	for _, place := range report.Places {
		require.Equal(t, "rendered", place.State, "place %s", place.EntityID)
		require.True(t, place.Presented, "place %s", place.EntityID)
		require.Equal(t, wantScopes[place.EntityID], place.Scope, "place %s", place.EntityID)
	}
	t.Logf("country/region/city map artifact=%s", path)
}

// Fixtures shared with the retired per-scene projection test: the certified
// word timing and the grounded occurrence the map window is derived from.
// They moved here with the end-to-end map test, which is the surviving
// owner of this scenario (OVL-03).

func groundedPlaceTiming() capabilityaudio.SpeechTimingArtifact {
	return capabilityaudio.SpeechTimingArtifact{
		Version: capabilityaudio.SpeechTimingVersion, Provider: "edge_tts",
		BoundaryMode: capabilityaudio.BoundaryWord, Language: "en",
		TextSHA256: "text-hash", AudioSHA256: "audio-hash", DurationUS: 900_000,
		Words: []capabilityaudio.SpeechWordTiming{
			{Index: 0, Text: "We", StartUS: 0, EndUS: 100_000},
			{Index: 1, Text: "drove", StartUS: 100_000, EndUS: 300_000},
			{Index: 2, Text: "into", StartUS: 300_000, EndUS: 500_000},
			{Index: 3, Text: "New", StartUS: 500_000, EndUS: 700_000},
			{Index: 4, Text: "Orleans", StartUS: 700_000, EndUS: 900_000},
		},
	}
}

func groundedPlaceOccurrence() capabilityentities.EntityOccurrence {
	return capabilityentities.EntityOccurrence{
		EntityID: capabilityentities.StableEntityID("GPE", "New Orleans"),
		Name:     "New Orleans", Type: "GPE", SceneID: "scene-0",
		TextStart: 17, TextEnd: 28, WordStart: 3, WordEnd: 4,
		LocalStartUS: 500_000, LocalEndUS: 900_000,
		TimelineStartUS: 0, AudioStartUS: 500_000, AudioEndUS: 900_000,
		Confidence: 0.93,
	}
}
