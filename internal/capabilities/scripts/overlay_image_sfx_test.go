package scriptgeneration

import (
	"context"
	"strings"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"go.uber.org/zap"
)

func imageSFXTestPlan() *capmodel.OverlayPlan {
	plan := &capmodel.OverlayPlan{
		SchemaVersion: capmodel.SchemaVersionPlan, PlanID: "plan-image-sfx", VideoID: "video",
		Width: 1920, Height: 1080, FPSNum: 24, FPSDen: 1,
		Items: []capmodel.OverlayItem{
			{
				ID: "scene-1:img:late", SceneID: "scene_1", Kind: "image", TemplateID: "image_popup",
				StartMs: 2000, EndMs: 2800,
				AssetRefs: []capmodel.OverlayAssetRef{{AssetID: "late", SHA256: strings.Repeat("b", 64), URL: "assets/late.png"}},
			},
			{
				ID: "scene-1:img:early", SceneID: "scene_1", Kind: "image", TemplateID: "image_popup",
				StartMs: 1000, EndMs: 1800,
				AssetRefs: []capmodel.OverlayAssetRef{{AssetID: "early", SHA256: strings.Repeat("a", 64), URL: "assets/early.png"}},
			},
		},
	}
	if err := plan.Validate(); err != nil {
		panic(err)
	}
	return plan
}

func TestOverlaySFXIntentsBindExplicitPinsBySceneAndStartOrder(t *testing.T) {
	// An entrance accent is capped at MaxEntranceSFXDurationMS (300 ms). The
	// test used 2000 ms, an input the ingress validator has rejected since the
	// cap landed; keep the pin valid and let it sit inside the 800 ms window.
	long := scriptpkg.MaxEntranceSFXDurationMS
	gain := -6.0
	pins := []scriptpkg.OverlayImageAsset{{
		SceneID: "scene_1", AssetID: "image-pin",
		SoundEffect: &scriptpkg.OverlayImageSoundEffect{AssetID: "whoosh", GainDB: &gain, DurationMS: &long},
	}}
	req := GenerateRequest{OverlayImages: pins}
	intents, err := overlaySFXIntentsForPlan(req, imageSFXTestPlan(), nil)
	if err != nil {
		t.Fatalf("project explicit image SFX: %v", err)
	}
	if len(intents) != 1 {
		t.Fatalf("intents = %d, want 1 (one pin, one image item)", len(intents))
	}
	cue := intents[0]
	// The earliest image item is the first positional candidate, and the pin
	// sits inside that image's 800 ms visible window.
	if cue.AssetID != "whoosh" || cue.AtMS != 1000 || cue.DurationMS != scriptpkg.MaxEntranceSFXDurationMS || cue.GainDB != -6 {
		t.Fatalf("cue = %+v, want whoosh at 1000ms with the %dms entrance cap at -6dB", cue, scriptpkg.MaxEntranceSFXDurationMS)
	}
}

func TestOverlaySFXIntentsRandomEmitsOneCueAtClipStart(t *testing.T) {
	plan := &capmodel.OverlayPlan{
		PlanID: "plan-chain", VideoID: "video",
		Items: []capmodel.OverlayItem{{
			ID: "chain:1", SceneID: "scene_1", Kind: "image", TemplateID: "image_popup",
			StartMs: 1000, EndMs: 4000,
			AssetRefs: []capmodel.OverlayAssetRef{{AssetID: "chain", SHA256: strings.Repeat("c", 64)}},
			ImageLayers: []capmodel.OverlayImageLayer{
				{ID: "a", AssetID: "a", StartMS: 0, EndMS: 1000},
				{ID: "b", AssetID: "b", StartMS: 1000, EndMS: 2200},
				// A simultaneous layer at the same start must not add a cue.
				{ID: "b2", AssetID: "b2", StartMS: 1000, EndMS: 1800},
				{ID: "c", AssetID: "c", StartMS: 2200, EndMS: 3000},
			},
		}},
	}
	req := GenerateRequest{AudioConfig: AudioConfig{RandomSFXOnImageOverlay: true}}
	intents, err := overlaySFXIntentsForPlan(req, plan, nil)
	if err != nil {
		t.Fatalf("project random chain SFX: %v", err)
	}
	// A chain is ONE clip: the cue fires once at its start, never again on an
	// internal segment boundary.
	if len(intents) != 1 {
		t.Fatalf("intents = %d, want one cue at the clip start", len(intents))
	}
	intent := intents[0]
	if intent.AtMS != 1000 {
		t.Fatalf("cue at %dms, want the item start 1000ms", intent.AtMS)
	}
	// One cue on a 3s window keeps the audible default gain and the full
	// natural cue length: nothing truncates it to 250ms anymore.
	if intent.DurationMS != overlaySFXCueDurationMS || intent.GainDB != overlaySFXCueGainDB {
		t.Fatalf("cue = %+v, want the -10dB cue at its natural length", intent)
	}
	if !isBuiltInWhoosh(intent.AssetID) {
		t.Fatalf("asset %q is not a bound whoosh alias", intent.AssetID)
	}
	// Determinism: retries must select the same cue.
	again, err := overlaySFXIntentsForPlan(req, plan, nil)
	if err != nil {
		t.Fatalf("re-project random chain SFX: %v", err)
	}
	for i := range intents {
		if intents[i] != again[i] {
			t.Fatalf("intent %d is not deterministic: %+v vs %+v", i, intents[i], again[i])
		}
	}
}

func TestOverlaySFXIntentsRandomUsesIndexedPool(t *testing.T) {
	pool := []string{"sfx_indexed_a", "sfx_indexed_b", "sfx_indexed_c"}
	intents, err := overlaySFXIntentsForPlan(GenerateRequest{AudioConfig: AudioConfig{RandomSFXOnImageOverlay: true}}, imageSFXTestPlan(), pool)
	if err != nil {
		t.Fatalf("project random SFX with indexed pool: %v", err)
	}
	if len(intents) != 2 {
		t.Fatalf("intents = %d, want one per image item", len(intents))
	}
	allowed := map[string]struct{}{}
	for _, id := range pool {
		allowed[id] = struct{}{}
	}
	for i, intent := range intents {
		if _, ok := allowed[intent.AssetID]; !ok {
			t.Fatalf("intent %d asset %q is not in the supplied indexed pool", i, intent.AssetID)
		}
		// The editorial default is a 0.3s entrance, well inside the fixture's
		// 800ms image windows.
		if intent.DurationMS != scriptpkg.MaxEntranceSFXDurationMS || intent.GainDB != overlaySFXCueGainDB {
			t.Fatalf("intent %d = %+v, want the -10dB 300ms cue", i, intent)
		}
	}
}

func TestOverlayGroupSFXPoliciesCoverAllOverlayGroupsAndHonorDefaults(t *testing.T) {
	plan := &capmodel.OverlayPlan{PlanID: "group-sfx", Items: []capmodel.OverlayItem{
		{ID: "map", Kind: "map", StartMs: 100, EndMs: 1000},
		{ID: "date", Kind: "date", TemplateID: "TIMELINE_DATE_CARD", StartMs: 1100, EndMs: 2000},
		{ID: "number", Kind: "metric_stat_card", TemplateID: "METRIC_STAT_CARD", StartMs: 2100, EndMs: 3000},
		{ID: "chart", Kind: "chart_card", StartMs: 3100, EndMs: 4000},
		{ID: "entity", Kind: "entity_card", StartMs: 4100, EndMs: 5000},
		{ID: "image", Kind: "image", StartMs: 5100, EndMs: 6000, AssetRefs: []capmodel.OverlayAssetRef{{AssetID: "img"}}},
		{ID: "phrase", Kind: "text_phrase", StartMs: 6100, EndMs: 7000},
	}}
	gain, duration := -12.0, int64(400)
	req := GenerateRequest{AudioConfig: AudioConfig{
		RandomSFXOnImageOverlay: true, RandomSFXOnPhraseOverlay: true,
		OverlayGroupSFX: map[string]scriptpkg.GroupSFXPolicy{
			"default":  {Mode: "none"},
			"maps":     {Mode: "fixed", AssetID: "map-hit", GainDB: &gain, DurationMS: &duration},
			"dates":    {Mode: "fixed", AssetID: "date-hit"},
			"numbers":  {Mode: "fixed", AssetID: "number-hit"},
			"charts":   {Mode: "fixed", AssetID: "chart-hit"},
			"entities": {Mode: "fixed", AssetID: "entity-hit"},
			"images":   {Mode: "fixed", AssetID: "image-hit"},
		},
	}}
	intents, err := overlaySFXGroupIntentsForPlan(req, plan, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(intents) != 6 {
		t.Fatalf("intents=%+v, want six configured groups; default none must suppress legacy phrase random", intents)
	}
	want := map[int64]string{100: "map-hit", 1100: "date-hit", 2100: "number-hit", 3100: "chart-hit", 4100: "entity-hit", 5100: "image-hit"}
	for _, intent := range intents {
		if want[intent.AtMS] != intent.AssetID {
			t.Errorf("at %d: asset=%q, want %q", intent.AtMS, intent.AssetID, want[intent.AtMS])
		}
		if intent.AtMS == 100 && (intent.GainDB != gain || intent.DurationMS != duration) {
			t.Errorf("map intent=%+v, want configured gain/duration", intent)
		}
	}
}

func TestOverlayGroupSFXRandomFamilyFallsBackToFlatPoolWhenFamilyUnindexed(t *testing.T) {
	// The catalog may hold no asset of the requested family yet (whoosh and
	// impact are declared but not indexed in production). That must not
	// silence the group: the flat editorial pool is the fallback.
	req := GenerateRequest{AudioConfig: AudioConfig{OverlayGroupSFX: map[string]scriptpkg.GroupSFXPolicy{
		"default": {Mode: "none"}, "phrases": {Mode: "random", Family: "whoosh"},
	}}}
	plan := &capmodel.OverlayPlan{PlanID: "family-fallback", Items: []capmodel.OverlayItem{{ID: "p", Kind: "text_phrase", StartMs: 10, EndMs: 800}}}
	intents, err := overlaySFXGroupIntentsForPlan(req, plan, []string{"photo-only"}, map[string][]string{"whoosh": nil, "photo": {"photo-only"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(intents) != 1 || intents[0].AssetID != "photo-only" {
		t.Fatalf("empty-family fallback=%+v, want photo-only from the flat pool", intents)
	}
}

func TestOverlayGroupSFXCollapsesSimultaneousGeneratedCues(t *testing.T) {
	// An image card and an entity card that become visible on the same frame
	// used to fire two effects at once. One cue survives; a caller pin is not
	// collapsed.
	plan := &capmodel.OverlayPlan{PlanID: "same-frame", Items: []capmodel.OverlayItem{
		{ID: "img", Kind: "image", StartMs: 2000, EndMs: 3000, AssetRefs: []capmodel.OverlayAssetRef{{AssetID: "img"}}},
		{ID: "entity", Kind: "entity_card", StartMs: 2000, EndMs: 3000},
	}}
	req := GenerateRequest{AudioConfig: AudioConfig{OverlayGroupSFX: map[string]scriptpkg.GroupSFXPolicy{
		"default": {Mode: "fixed", AssetID: "group-hit"},
	}}}
	intents, err := overlaySFXGroupIntentsForPlan(req, plan, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(intents) != 1 || intents[0].AtMS != 2000 {
		t.Fatalf("same-frame intents=%+v, want exactly one generated cue", intents)
	}
}

func TestOverlayGroupSFXTrimsBuiltInWhooshLeadIn(t *testing.T) {
	// A built-in whoosh carries ~280 ms of lead-in; the group lane plays its
	// transient by skipping that silence instead of opening on it.
	duration := int64(250)
	req := GenerateRequest{AudioConfig: AudioConfig{OverlayGroupSFX: map[string]scriptpkg.GroupSFXPolicy{
		"default": {Mode: "fixed", AssetID: "whoosh1", DurationMS: &duration},
	}}}
	plan := &capmodel.OverlayPlan{PlanID: "whoosh-trim", Items: []capmodel.OverlayItem{{ID: "p", Kind: "text_phrase", StartMs: 0, EndMs: 3000}}}
	intents, err := overlaySFXGroupIntentsForPlan(req, plan, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(intents) != 1 || intents[0].SourceInMS != scriptpkg.DefaultClipStartSFXSourceInMS {
		t.Fatalf("intents=%+v, want source_in_ms=%d on the built-in whoosh", intents, scriptpkg.DefaultClipStartSFXSourceInMS)
	}
}

func TestOverlayGroupSFXRandomFamilyUsesOnlyThatFamilyPool(t *testing.T) {
	req := GenerateRequest{AudioConfig: AudioConfig{OverlayGroupSFX: map[string]scriptpkg.GroupSFXPolicy{
		"default": {Mode: "none"}, "phrases": {Mode: "random", Family: "photo"},
	}}}
	plan := &capmodel.OverlayPlan{PlanID: "family", Items: []capmodel.OverlayItem{{ID: "p", Kind: "text_phrase", StartMs: 10, EndMs: 800}}}
	intents, err := overlaySFXGroupIntentsForPlan(req, plan, []string{"transition-only"}, map[string][]string{"photo": {"photo-only"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(intents) != 1 || intents[0].AssetID != "photo-only" {
		t.Fatalf("family selection=%+v, want photo-only", intents)
	}
}

func TestOverlaySFXIntentsRandomImageLaneCoversEntityImageButNotPhrase(t *testing.T) {
	plan := &capmodel.OverlayPlan{
		PlanID: "plan-entity-sfx", VideoID: "video",
		Items: []capmodel.OverlayItem{
			{
				ID: "entity:1", SceneID: "scene_1", Kind: "entity_image", TemplateID: "ENTITY_IMAGE",
				Text: "Tim Cook", EntityCaption: "Tim Cook",
				StartMs: 1500, EndMs: 3000,
				AssetRefs: []capmodel.OverlayAssetRef{{AssetID: "entity", SHA256: strings.Repeat("d", 64)}},
			},
			{ID: "phrase:1", SceneID: "scene_1", Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", StartMs: 3200, EndMs: 4000},
		},
	}
	intents, err := overlaySFXIntentsForPlan(GenerateRequest{AudioConfig: AudioConfig{RandomSFXOnImageOverlay: true}}, plan, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(intents) != 1 || intents[0].AtMS != 1500 {
		t.Fatalf("image lane = %+v, want one cue on the entity image at 1500ms", intents)
	}
	if !isBuiltInWhoosh(intents[0].AssetID) {
		t.Fatalf("asset %q is not a built-in whoosh alias", intents[0].AssetID)
	}
	if withoutOptIn, err := overlaySFXIntentsForPlan(GenerateRequest{}, plan, nil); err != nil || len(withoutOptIn) != 0 {
		t.Fatalf("image SFX must remain opt-in: intents=%v err=%v", withoutOptIn, err)
	}
}

func TestOverlaySFXIntentsRandomPhraseCuesFollowPhraseSegments(t *testing.T) {
	plan := &capmodel.OverlayPlan{
		PlanID: "plan-phrase-sfx", VideoID: "video",
		Items: []capmodel.OverlayItem{
			{ID: "phrase-one", SceneID: "scene_1", Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", StartMs: 500, EndMs: 1400},
			{
				ID: "phrase-chain", SceneID: "scene_1", Kind: "phrase_chain", TemplateID: "PHRASE_CHAIN",
				StartMs: 2000, EndMs: 5000,
				Params: map[string]any{"chain_segments": []any{
					map[string]any{"kind": "text_phrase", "template_id": "IMPORTANT_PHRASE", "start_us": float64(2_000_000), "duration_us": float64(1_000_000)},
					map[string]any{"kind": "text_phrase", "template_id": "IMPORTANT_PHRASE", "start_us": float64(3_300_000), "duration_us": float64(1_200_000)},
				}},
			},
		},
	}
	request := GenerateRequest{AudioConfig: AudioConfig{RandomSFXOnPhraseOverlay: true}}
	pool := []string{"phrase_sfx_a", "phrase_sfx_b", "phrase_sfx_c"}
	intents, err := overlaySFXIntentsForPlan(request, plan, pool)
	if err != nil {
		t.Fatalf("project phrase SFX: %v", err)
	}
	if len(intents) != 3 {
		t.Fatalf("intents = %d, want one per standalone phrase and phrase-chain segment", len(intents))
	}
	wantStarts := []int64{500, 2000, 3300}
	for i, intent := range intents {
		if intent.AtMS != wantStarts[i] {
			t.Errorf("intent %d starts at %dms, want %dms", i, intent.AtMS, wantStarts[i])
		}
		if intent.DurationMS != overlaySFXCueDurationMS || intent.GainDB != overlaySFXCueGainDB {
			t.Errorf("intent %d = %+v, want the editorial 250ms/-18dB cue", i, intent)
		}
		if !containsSFXTestString(pool, intent.AssetID) {
			t.Errorf("intent %d asset %q is outside the indexed pool", i, intent.AssetID)
		}
	}
	withoutOptIn, err := overlaySFXIntentsForPlan(GenerateRequest{}, plan, pool)
	if err != nil || len(withoutOptIn) != 0 {
		t.Fatalf("phrase SFX must remain opt-in: intents=%v err=%v", withoutOptIn, err)
	}
}

func containsSFXTestString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func isBuiltInWhoosh(assetID string) bool {
	for _, alias := range scriptpkg.BuiltInWhooshAliases() {
		if alias == assetID {
			return true
		}
	}
	return false
}

func TestOverlaySFXIntentsFailClosed(t *testing.T) {
	over := []scriptpkg.OverlayImageAsset{
		{SceneID: "scene_1", SoundEffect: &scriptpkg.OverlayImageSoundEffect{AssetID: "whoosh"}},
		{SceneID: "scene_1", SoundEffect: &scriptpkg.OverlayImageSoundEffect{AssetID: "whoosh"}},
		{SceneID: "scene_1", SoundEffect: &scriptpkg.OverlayImageSoundEffect{AssetID: "whoosh"}},
	}
	if _, err := overlaySFXIntentsForPlan(GenerateRequest{OverlayImages: over}, imageSFXTestPlan(), nil); err == nil ||
		!strings.Contains(err.Error(), "declares 3 cues") {
		t.Fatalf("more cues than image items must fail closed, got %v", err)
	}

	invalid := []scriptpkg.OverlayImageAsset{{
		SceneID: "scene_1", SoundEffect: &scriptpkg.OverlayImageSoundEffect{},
	}}
	if _, err := overlaySFXIntentsForPlan(GenerateRequest{OverlayImages: invalid}, imageSFXTestPlan(), nil); err == nil ||
		!strings.Contains(err.Error(), "asset_id is required") {
		t.Fatalf("invalid cue must fail closed, got %v", err)
	}
}

// TestExtendAudioPlanWithOverlaySFXAddsCuesAndAssets certifies the wiring: the
// projected cues become SFX events on the compiled master plan and every
// referenced alias is present in the merged resolved-asset table.
func TestExtendAudioPlanSubstitutesUnmaterializableCue(t *testing.T) {
	// A catalog row can outlive its bytes (no local copy, no Drive source).
	// The cue must fall back to another pooled asset instead of failing the
	// whole run, and the sealed plan must reference the substituted id.
	timeline := capabilityaudio.CanonicalTimeline{
		Version: capabilityaudio.TimelineVersion, DurationUS: 10_000_000,
		Segments: []capabilityaudio.TimelineSegment{{
			ID: "scene_1", Index: 0, TimelineStartUS: 0, DurationUS: 10_000_000,
		}},
	}
	plan, err := capabilityaudio.Compile(timeline, capabilityaudio.DefaultAudioProfile())
	if err != nil {
		t.Fatalf("compile fixture plan: %v", err)
	}
	source := newFakeAudioAssetSource(map[string]string{"live-cue": "/m/live.m4a"})
	source.assets["live-cue"] = capabilityaudio.ResolvedAudioAsset{AssetID: "live-cue", Path: "/m/live.m4a", DurationUS: 800_000}
	source.pool = []string{"live-cue"}
	req := GenerateRequest{AudioConfig: AudioConfig{OverlayGroupSFX: map[string]scriptpkg.GroupSFXPolicy{
		"default": {Mode: "fixed", AssetID: "missing-cue"},
	}}}
	runner := &Runner{audioAssetSource: source, log: zap.NewNop()}
	extended, assets, err := runner.extendAudioPlanWithOverlaySFX(
		context.Background(), "run", req, &GenerateResult{OverlayPlan: imageSFXTestPlan()}, timeline, plan, nil)
	if err != nil {
		t.Fatalf("a missing cue asset must not fail the run: %v", err)
	}
	sfx := 0
	for _, track := range extended.Tracks {
		if track.Role != capabilityaudio.TrackSFX {
			continue
		}
		for _, event := range track.Events {
			sfx++
			if event.AssetID != "live-cue" {
				t.Fatalf("sealed cue %+v, want the substituted live-cue", event)
			}
		}
	}
	if sfx != 2 {
		t.Fatalf("sfx events = %d, want one per image window", sfx)
	}
	found := false
	for _, asset := range assets {
		if asset.AssetID == "live-cue" && asset.Path == "/m/live.m4a" {
			found = true
		}
	}
	if !found {
		t.Fatalf("merged assets = %+v, want the substituted cue", assets)
	}
}

func TestExtendAudioPlanWithOverlaySFXAddsCuesAndAssets(t *testing.T) {
	timeline := capabilityaudio.CanonicalTimeline{
		Version: capabilityaudio.TimelineVersion, DurationUS: 10_000_000,
		Segments: []capabilityaudio.TimelineSegment{{
			ID: "scene_1", Index: 0, TimelineStartUS: 0, DurationUS: 10_000_000,
		}},
	}
	plan, err := capabilityaudio.Compile(timeline, capabilityaudio.DefaultAudioProfile())
	if err != nil {
		t.Fatalf("compile fixture plan: %v", err)
	}
	before := plan.PlanSHA256
	source := newFakeAudioAssetSource(nil)
	for _, alias := range scriptpkg.BuiltInWhooshAliases() {
		canonical := capabilityaudio.CanonicalAssetID(alias)
		source.assets[canonical] = capabilityaudio.ResolvedAudioAsset{AssetID: canonical, Path: "/p/" + alias + ".m4a"}
	}
	runner := &Runner{audioAssetSource: source, log: zap.NewNop()}
	result := &GenerateResult{OverlayPlan: imageSFXTestPlan()}
	extended, assets, err := runner.extendAudioPlanWithOverlaySFX(
		context.Background(), "run", GenerateRequest{AudioConfig: AudioConfig{RandomSFXOnImageOverlay: true}}, result, timeline, plan, nil)
	if err != nil {
		t.Fatalf("extend master plan: %v", err)
	}
	sfx := 0
	var starts []int64
	for _, track := range extended.Tracks {
		if track.Role != capabilityaudio.TrackSFX {
			continue
		}
		for _, event := range track.Events {
			sfx++
			starts = append(starts, event.TimelineStartUS)
		}
	}
	if sfx != 2 || len(starts) != 2 || starts[0] != 1_000_000 || starts[1] != 2_000_000 {
		t.Fatalf("sfx events = %d at %v, want the two image windows at 1s and 2s", sfx, starts)
	}
	// The sealed cue carries the AUDIBLE default (-10dB, not -18dB), the 0.3s
	// entrance length, and the built-in whoosh lead-in trim.
	for _, track := range extended.Tracks {
		if track.Role != capabilityaudio.TrackSFX {
			continue
		}
		for _, event := range track.Events {
			if event.GainDB != overlaySFXCueGainDB || event.DurationUS != scriptpkg.MaxEntranceSFXDurationMS*1000 {
				t.Fatalf("sealed cue %+v, want %.1fdB and a %dms cue", event, overlaySFXCueGainDB, scriptpkg.MaxEntranceSFXDurationMS)
			}
			if event.SourceInUS != scriptpkg.DefaultClipStartSFXSourceInMS*1000 {
				t.Fatalf("sealed cue %+v, want source_in_ms=%d on the built-in whoosh", event, scriptpkg.DefaultClipStartSFXSourceInMS)
			}
		}
	}
	if extended.PlanSHA256 == before {
		t.Fatal("the extended master plan must be re-sealed")
	}
	if err := extended.Validate(); err != nil {
		t.Fatalf("extended master plan must validate: %v", err)
	}
	if len(assets) == 0 {
		t.Fatal("the merged asset table must carry the resolved cue aliases")
	}
	for _, asset := range assets {
		if asset.Path == "" {
			t.Fatalf("asset %q has an empty path", asset.AssetID)
		}
	}
}

func TestOverlayImageSFXPayloadValidation(t *testing.T) {
	valid := &scriptpkg.GenerationEnvelopeV2{
		Version: 3,
		Items: []scriptpkg.GenerationItemV2{{
			Source: scriptpkg.SourceSpec{Type: "text", Topic: "image sfx"},
			OverlayImages: []scriptpkg.OverlayImageAsset{{
				SceneID: "scene_1", AssetID: "image", LocalPath: "/tmp/a.png", SHA256: strings.Repeat("a", 64),
				SoundEffect: &scriptpkg.OverlayImageSoundEffect{AssetID: "whoosh"},
			}},
			ScriptParams: scriptpkg.ScriptSpec{TargetWords: 100},
		}},
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid per-image SFX payload rejected: %v", err)
	}

	missingAsset := valid
	missingAsset.Items = append([]scriptpkg.GenerationItemV2(nil), valid.Items...)
	missingAsset.Items[0].OverlayImages = []scriptpkg.OverlayImageAsset{{
		SceneID: "scene_1", SoundEffect: &scriptpkg.OverlayImageSoundEffect{},
	}}
	if err := missingAsset.Validate(); err == nil || !strings.Contains(err.Error(), "asset_id is required") {
		t.Fatalf("missing asset_id must be rejected, got %v", err)
	}

	missingScene := valid
	missingScene.Items = append([]scriptpkg.GenerationItemV2(nil), valid.Items...)
	badGain := 30.0
	missingScene.Items[0].OverlayImages = []scriptpkg.OverlayImageAsset{{
		SoundEffect: &scriptpkg.OverlayImageSoundEffect{AssetID: "whoosh", GainDB: &badGain},
	}}
	if err := missingScene.Validate(); err == nil || !strings.Contains(err.Error(), "requires scene_id") {
		t.Fatalf("scene-less cue must be rejected, got %v", err)
	}
}

// imageChainSFXTestPlan is a classic fused image chain: five photos, each
// visible for one second, starting at 10s in the plan. The item-level window
// spans the whole chain; only the segments identify the individual images.
func imageChainSFXTestPlan() *capmodel.OverlayPlan {
	segments := make([]any, 0, 5)
	for index, assetID := range []string{"img-a", "img-b", "img-c", "img-d", "img-e"} {
		segments = append(segments, map[string]any{
			"kind":        "image",
			"asset_id":    assetID,
			"start_us":    float64(10_000_000 + index*1_000_000),
			"duration_us": float64(1_000_000),
		})
	}
	return &capmodel.OverlayPlan{
		PlanID: "plan-image-chain-sfx", VideoID: "video",
		Items: []capmodel.OverlayItem{{
			ID: "chain-1", SceneID: "scene_1", Kind: capmodel.KindImageChain, TemplateID: capmodel.TemplateImageChain,
			StartMs: 10_000, EndMs: 15_000,
			Params: map[string]any{"chain_segments": segments},
		}},
	}
}

func TestOverlaySFXIntentsImageChainCuesEveryImage(t *testing.T) {
	pool := []string{"chain_a", "chain_b", "chain_c", "chain_d", "chain_e"}
	req := GenerateRequest{AudioConfig: AudioConfig{RandomSFXOnImageOverlay: true}}
	intents, err := overlaySFXIntentsForPlan(req, imageChainSFXTestPlan(), pool)
	if err != nil {
		t.Fatalf("project image-chain SFX: %v", err)
	}
	if len(intents) != 5 {
		t.Fatalf("intents = %+v, want one cue per chain image (5)", intents)
	}
	for index, intent := range intents {
		wantStart := int64(10_000 + index*1_000)
		if intent.AtMS != wantStart {
			t.Errorf("intent %d starts at %dms, want the segment start %dms", index, intent.AtMS, wantStart)
		}
		if intent.DurationMS != overlaySFXCueDurationMS || intent.GainDB != overlaySFXCueGainDB {
			t.Errorf("intent %d = %+v, want the natural cue length at the canonical gain", index, intent)
		}
		if !containsSFXTestString(pool, intent.AssetID) {
			t.Errorf("intent %d asset %q is outside the indexed pool", index, intent.AssetID)
		}
	}
	again, err := overlaySFXIntentsForPlan(req, imageChainSFXTestPlan(), pool)
	if err != nil {
		t.Fatalf("re-project image-chain SFX: %v", err)
	}
	for index := range intents {
		if intents[index] != again[index] {
			t.Fatalf("intent %d is not deterministic: %+v vs %+v", index, intents[index], again[index])
		}
	}
}

func TestOverlaySFXIntentsImageChainBindsEachPinToItsImage(t *testing.T) {
	assetIDs := []string{"img-a", "img-b", "img-c", "img-d", "img-e"}
	pins := make([]scriptpkg.OverlayImageAsset, 0, len(assetIDs))
	for _, assetID := range assetIDs {
		pins = append(pins, scriptpkg.OverlayImageAsset{
			SceneID:     "scene_1",
			AssetID:     assetID,
			SoundEffect: &scriptpkg.OverlayImageSoundEffect{AssetID: "cue-" + assetID},
		})
	}
	req := GenerateRequest{
		OverlayImages: pins,
		AudioConfig:   AudioConfig{OverlayGroupSFX: map[string]scriptpkg.GroupSFXPolicy{"default": {Mode: "none"}}},
	}
	intents, err := overlaySFXIntentsForPlan(req, imageChainSFXTestPlan(), nil)
	if err != nil {
		t.Fatalf("project pinned image-chain SFX: %v", err)
	}
	if len(intents) != len(assetIDs) {
		t.Fatalf("intents = %+v, want one pinned cue per chain image", intents)
	}
	for index, intent := range intents {
		if want := "cue-" + assetIDs[index]; intent.AssetID != want {
			t.Errorf("intent %d asset = %q, want the pin of its own image %q", index, intent.AssetID, want)
		}
		if want := int64(10_000 + index*1_000); intent.AtMS != want {
			t.Errorf("intent %d starts at %dms, want %dms", index, intent.AtMS, want)
		}
		if intent.DurationMS != overlaySFXCueDurationMS {
			t.Errorf("intent %d duration = %dms, want the natural cue length inside the 1000ms window", index, intent.DurationMS)
		}
	}
}

func TestOverlayImageChainSFXReachesMasterAudioPlan(t *testing.T) {
	duration := int64(300)
	style := &scriptpkg.OverlayStyleSpec{
		TransitionIn: &scriptpkg.OverlayTransitionSpec{
			Preset: "fade_in", DurationFrames: 8,
			SoundEffect: &scriptpkg.OverlayImageSoundEffect{AssetID: "chain-in", DurationMS: &duration},
		},
	}
	req := GenerateRequest{
		OverlayStyle: style,
		AudioConfig:  AudioConfig{OverlayGroupSFX: map[string]scriptpkg.GroupSFXPolicy{"images": {Mode: "fixed", AssetID: "chain-hit"}}},
	}
	plan := imageChainSFXTestPlan()
	timeline := capabilityaudio.CanonicalTimeline{
		Version: capabilityaudio.TimelineVersion, DurationUS: 20_000_000,
		Segments: []capabilityaudio.TimelineSegment{{ID: "scene_1", Index: 0, TimelineStartUS: 0, DurationUS: 20_000_000}},
	}
	compiled, err := capabilityaudio.Compile(timeline, capabilityaudio.DefaultAudioProfile())
	if err != nil {
		t.Fatalf("compile fixture plan: %v", err)
	}
	source := newFakeAudioAssetSource(nil)
	for _, assetID := range []string{"chain-in", "chain-hit"} {
		canonical := capabilityaudio.CanonicalAssetID(assetID)
		source.assets[canonical] = capabilityaudio.ResolvedAudioAsset{AssetID: canonical, Path: "/p/" + assetID + ".m4a", DurationUS: 1_000_000}
	}
	runner := &Runner{audioAssetSource: source, log: zap.NewNop()}
	extended, assets, err := runner.extendAudioPlanWithOverlaySFX(
		context.Background(), "run", req, &GenerateResult{OverlayPlan: plan}, timeline, compiled, nil)
	if err != nil {
		t.Fatalf("extend master plan with chain cues: %v", err)
	}
	starts := []int64{}
	for _, track := range extended.Tracks {
		if track.Role != capabilityaudio.TrackSFX {
			continue
		}
		for _, event := range track.Events {
			starts = append(starts, event.TimelineStartUS)
		}
	}
	// The transition-in cue owns the chain entrance, then one cue per image
	// segment: the entry image is not doubled by the group lane.
	wantStarts := []int64{10_000_000, 11_000_000, 12_000_000, 13_000_000, 14_000_000}
	if len(starts) != len(wantStarts) {
		t.Fatalf("sealed SFX starts = %v, want %v", starts, wantStarts)
	}
	for index, start := range starts {
		if start != wantStarts[index] {
			t.Errorf("sealed SFX %d starts at %dus, want %dus", index, start, wantStarts[index])
		}
	}
	if len(assets) == 0 {
		t.Fatal("the merged asset table must carry the chain cues")
	}
}

// The planner may rewrite a segment's asset id (entity cards carry a display
// key), so a pin whose image asset id is absent from the plan must still bind
// in declaration order instead of failing the job.
func TestOverlaySFXIntentsImageChainFallsBackToPinOrder(t *testing.T) {
	pins := make([]scriptpkg.OverlayImageAsset, 0, 5)
	for index := 0; index < 5; index++ {
		pins = append(pins, scriptpkg.OverlayImageAsset{
			SceneID:     "scene_1",
			AssetID:     "pin-" + string(rune('a'+index)),
			SoundEffect: &scriptpkg.OverlayImageSoundEffect{AssetID: "cue-" + string(rune('a'+index))},
		})
	}
	req := GenerateRequest{
		OverlayImages: pins,
		AudioConfig:   AudioConfig{OverlayGroupSFX: map[string]scriptpkg.GroupSFXPolicy{"default": {Mode: "none"}}},
	}
	intents, err := overlaySFXIntentsForPlan(req, imageChainSFXTestPlan(), nil)
	if err != nil {
		t.Fatalf("project positional image-chain pins: %v", err)
	}
	if len(intents) != len(pins) {
		t.Fatalf("intents = %+v, want one cue per chain image", intents)
	}
	for index, intent := range intents {
		if want := "cue-" + string(rune('a'+index)); intent.AssetID != want {
			t.Errorf("intent %d asset = %q, want the pin in declaration order %q", index, intent.AssetID, want)
		}
	}
}
