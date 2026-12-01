package overlayplan

import (
	"slices"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	capabilityoverlay "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays"
	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// TestReanchorPhrasePlanItemsKeepsPlannerWindowWhenNotAnchored pins the replay
// contract: when the certified voiceover timing no longer contains the phrase
// surface (a cached plan replayed over a regenerated transcript), the item must
// keep its planner window with an explicit reason instead of failing the whole
// generation at COMPILING_AUDIO.
func TestReanchorPhrasePlanItemsKeepsPlannerWindowWhenNotAnchored(t *testing.T) {
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{{
		ID:         "short-phrase-editorial-focus-resolve__causa-ilary-effetto-causa",
		SceneID:    "scene-03",
		Kind:       "text_phrase",
		TemplateID: "IMPORTANT_PHRASE",
		Text:       "causa ilary effetto causa",
		StartUS:    1_000_000,
		DurationUS: 2_000_000,
	}}}
	result := &contract.GenerateResult{}
	result.SceneSpeechTimings = []capabilityaudio.SceneSpeechTiming{{
		SceneID: "scene-03",
		Words: []capabilityaudio.SpeechWordTiming{
			{Text: "un'altra", StartUS: 0, EndUS: 400_000},
			{Text: "frase", StartUS: 400_000, EndUS: 900_000},
		},
	}}

	if err := reanchorPhrasePlanItems(plan, result); err != nil {
		t.Fatalf("reanchorPhrasePlanItems() error = %v, want the planner window kept", err)
	}
	item := plan.Items[0]
	if item.StartUS != 1_000_000 || item.DurationUS != 2_000_000 {
		t.Fatalf("window = [%d,+%d], want the planner window [1000000,+2000000]", item.StartUS, item.DurationUS)
	}
	if got := item.Params["phrase_anchor_reason"]; got != "not_anchored" {
		t.Fatalf("phrase_anchor_reason = %v, want not_anchored", got)
	}
	if got := item.Params["phrase_anchor"]; got != "planner_window" {
		t.Fatalf("phrase_anchor = %v, want planner_window", got)
	}
}

func TestMaterializeExplicitPhraseRequestsRestoresMissingGroundedPhrase(t *testing.T) {
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{{
		ID: "existing-phrase", SceneID: "scene-1", Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE",
		Text: "first line", StartUS: 2_000_000, DurationUS: 400_000,
	}}}
	result := &contract.GenerateResult{
		SourceLanguage: "en",
		Scenes: []contract.Scene{{
			ID: "scene-1", DurationMS: 4000, Text: map[contract.Language]string{"en": "first line second phrase"},
			Annotations: &scriptpkg.SceneAnnotations{Language: "en", ImportantPhrases: []scriptpkg.AnnotationSpan{
				{Text: "first line", Score: 1},
				{Text: "second phrase", Score: 1},
			}},
		}},
		ResolvedScenes: []contract.ResolvedScene{{ID: "scene-1", TimelineStartUS: 2_000_000}},
	}
	result.SceneSpeechTimings = []capabilityaudio.SceneSpeechTiming{{
		SceneID: "scene-1", Words: []capabilityaudio.SpeechWordTiming{
			{Text: "first", StartUS: 0, EndUS: 200_000},
			{Text: "line", StartUS: 200_000, EndUS: 400_000},
			{Text: "second", StartUS: 500_000, EndUS: 700_000},
			{Text: "phrase", StartUS: 700_000, EndUS: 900_000},
		},
	}}

	materializeExplicitPhraseRequests(plan, result, "en", 5)
	if len(plan.Items) != 2 {
		t.Fatalf("phrase items = %+v, want existing and restored explicit phrase", plan.Items)
	}
	got := plan.Items[1]
	if got.Text != "second phrase" || got.StartUS != 2_500_000 || got.DurationUS != 850_000 {
		t.Fatalf("restored phrase = %+v, want text and readable 850ms window", got)
	}
}

func TestMaterializeExplicitPhraseRequestsContinuesAfterSceneCap(t *testing.T) {
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{{
		ID: "scene-1-phrase", SceneID: "scene-1", Kind: "text_phrase", Text: "already used phrase",
		StartUS: 2_000_000, DurationUS: 850_000,
	}}}
	result := &contract.GenerateResult{
		SourceLanguage: "en",
		Scenes: []contract.Scene{
			{ID: "scene-1", Text: map[contract.Language]string{"en": "already used phrase"}, Annotations: &scriptpkg.SceneAnnotations{Language: "en", ImportantPhrases: []scriptpkg.AnnotationSpan{{Text: "already used phrase", Score: 1}}}},
			{ID: "scene-2", Text: map[contract.Language]string{"en": "second scene phrase"}, Annotations: &scriptpkg.SceneAnnotations{Language: "en", ImportantPhrases: []scriptpkg.AnnotationSpan{{Text: "second scene phrase", Score: 1}}}},
		},
		ResolvedScenes: []contract.ResolvedScene{{ID: "scene-1", TimelineStartUS: 2_000_000}, {ID: "scene-2", TimelineStartUS: 10_000_000}},
	}
	result.SceneSpeechTimings = []capabilityaudio.SceneSpeechTiming{
		{SceneID: "scene-1", Words: []capabilityaudio.SpeechWordTiming{{Text: "already", StartUS: 0, EndUS: 300_000}, {Text: "used", StartUS: 300_000, EndUS: 600_000}, {Text: "phrase", StartUS: 600_000, EndUS: 900_000}}},
		{SceneID: "scene-2", Words: []capabilityaudio.SpeechWordTiming{{Text: "second", StartUS: 0, EndUS: 300_000}, {Text: "scene", StartUS: 300_000, EndUS: 600_000}, {Text: "phrase", StartUS: 600_000, EndUS: 900_000}}},
	}

	materializeExplicitPhraseRequests(plan, result, "en", 5, 1)
	if len(plan.Items) != 2 || plan.Items[1].SceneID != "scene-2" {
		t.Fatalf("items = %+v, want scene-2 phrase despite scene-1 reaching its cap", plan.Items)
	}
}

func TestMaterializeExplicitLongPhraseUsesLongPhraseMotion(t *testing.T) {
	phrase := "Totti entered Roma’s Hall of Fame after his playing career"
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{{
		ID: "short-template", SceneID: "scene-1", Kind: "text_phrase", Text: "Short phrase",
		MotionID: "short_phrase_editorial_claude_terminal_focus", StartUS: 1_000_000, DurationUS: 850_000,
	}}}
	result := &contract.GenerateResult{
		SourceLanguage: "en",
		Scenes: []contract.Scene{{
			ID: "scene-1", Text: map[contract.Language]string{"en": phrase},
			Annotations: &scriptpkg.SceneAnnotations{Language: "en", ImportantPhrases: []scriptpkg.AnnotationSpan{{Text: phrase, Score: 1}}},
		}},
		ResolvedScenes: []contract.ResolvedScene{{ID: "scene-1", TimelineStartUS: 10_000_000}},
	}
	words := []string{"Totti", "entered", "Roma’s", "Hall", "of", "Fame", "after", "his", "playing", "career"}
	timings := make([]capabilityaudio.SpeechWordTiming, 0, len(words))
	for i, word := range words {
		start := int64(i) * 200_000
		timings = append(timings, capabilityaudio.SpeechWordTiming{Text: word, StartUS: start, EndUS: start + 200_000})
	}
	result.SceneSpeechTimings = []capabilityaudio.SceneSpeechTiming{{SceneID: "scene-1", Words: timings}}

	materializeExplicitPhraseRequests(plan, result, "en", 5)
	if len(plan.Items) != 2 {
		t.Fatalf("items = %+v, want the explicit long phrase restored", plan.Items)
	}
	if motions := capabilityoverlay.LongPhraseMotions(); !slices.Contains(motions, plan.Items[1].MotionID) {
		t.Fatalf("motion = %q, want one of the certified long phrase motions %v", plan.Items[1].MotionID, motions)
	}
}

func TestPhraseSceneCapsCountItemsAndKeepShortLongLanes(t *testing.T) {
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{
		{ID: "s1", SceneID: "scene-1", Kind: "text_phrase", Text: "Due carriere"},
		{ID: "s2", SceneID: "scene-1", Kind: "text_phrase", Text: "Prima della notorietà"},
		{ID: "l1", SceneID: "scene-1", Kind: "text_phrase", Text: "Il percorso sportivo resta legato alla squadra della capitale"},
		{ID: "l2", SceneID: "scene-1", Kind: "text_phrase", Text: "La televisione apre una strada professionale distinta"},
		{ID: "extra", SceneID: "scene-1", Kind: "text_phrase", Text: "Un’altra frase oltre il budget"},
		{ID: "dup", SceneID: "scene-2", Kind: "text_phrase", Text: "Due carriere"},
	}}
	enforcePhraseSceneCaps(plan, 4, 2, 2)
	if len(plan.Items) != 5 {
		t.Fatalf("kept %d phrases, want four in scene-1 and one in scene-2: %+v", len(plan.Items), plan.Items)
	}
	if plan.Items[4].SceneID != "scene-2" {
		t.Fatalf("same phrase in another scene was incorrectly deduplicated: %+v", plan.Items)
	}
}

func TestEnforcePhraseDurationFloorDropsUnreadableCards(t *testing.T) {
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{{
		ID: "too-short", SceneID: "scene-1", Kind: "text_phrase", Text: "Before the couple",
		StartUS: 1_000_000, DurationUS: 96_000,
	}}}
	enforcePhraseDurationFloor(plan)
	if len(plan.Items) != 0 {
		t.Fatalf("unreadable phrase survived: %+v", plan.Items)
	}
}

func TestReanchorPhrasePlanItemsKeepsReadableFloorWithinScene(t *testing.T) {
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{{
		ID: "short-phrase", SceneID: "scene-1", Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE",
		Text: "first coach", StartUS: 2_000_000, DurationUS: 1_000_000,
	}}}
	result := &contract.GenerateResult{
		Scenes: []contract.Scene{{ID: "scene-1", DurationMS: 5_000}},
	}
	result.SceneSpeechTimings = []capabilityaudio.SceneSpeechTiming{{SceneID: "scene-1", Words: []capabilityaudio.SpeechWordTiming{{
		Text: "first", StartUS: 1_000_000, EndUS: 1_250_000,
	}, {Text: "coach", StartUS: 1_250_000, EndUS: 1_553_000}}}}
	if err := reanchorPhrasePlanItems(plan, result); err != nil {
		t.Fatal(err)
	}
	if got := plan.Items[0].DurationUS; got != 850_000 {
		t.Fatalf("duration = %d, want readable 850000us", got)
	}
}

func TestReanchorPhraseChainKeepsSegmentStartingAtZeroInParentWindow(t *testing.T) {
	chain := capmodel.OverlayItem{
		ID: "mixed-chain", SceneID: "scene-1", Kind: capmodel.KindMixedChain,
		TemplateID: capmodel.TemplateMixedChain,
	}
	chain.SetChainSegments([]capmodel.ChainSegment{
		{Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", Text: "first line", StartUS: 0, DurationUS: 500_000},
		{Kind: "entity_image", AssetID: "verified-asset", StartUS: 1_000_000, DurationUS: 1_000_000},
	})
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{chain}}
	result := &contract.GenerateResult{}
	result.SceneSpeechTimings = []capabilityaudio.SceneSpeechTiming{{SceneID: "scene-1", Words: []capabilityaudio.SpeechWordTiming{
		{Text: "first", StartUS: 0, EndUS: 250_000},
		{Text: "line", StartUS: 250_000, EndUS: 500_000},
	}}}
	if err := reanchorPhrasePlanItems(plan, result); err != nil {
		t.Fatal(err)
	}
	if got := plan.Items[0].StartUSValue(); got != 0 {
		t.Fatalf("parent start = %d, want first segment start 0", got)
	}
	if err := capmodel.ValidateChainItem(plan.Items[0]); err != nil {
		t.Fatalf("reanchored chain is invalid: %v", err)
	}
}

func TestReanchorPhraseChainRepairsLegacyParentWindowWhenAnchorsDegrade(t *testing.T) {
	chain := capmodel.OverlayItem{
		ID: "phrase-chain", SceneID: "scene-1", Kind: capmodel.KindPhraseChain,
		TemplateID: capmodel.TemplatePhraseChain, StartMs: 100, EndMs: 400,
	}
	chain.SetChainSegments([]capmodel.ChainSegment{
		{Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", Text: "first phrase", StartUS: 0, DurationUS: 500_000},
		{Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", Text: "second phrase", StartUS: 1_000_000, DurationUS: 500_000},
	})
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{chain}}
	result := &contract.GenerateResult{}
	result.SceneSpeechTimings = []capabilityaudio.SceneSpeechTiming{{SceneID: "scene-1", Words: []capabilityaudio.SpeechWordTiming{
		{Text: "unmatched", StartUS: 0, EndUS: 300_000},
	}}}

	if err := reanchorPhrasePlanItems(plan, result); err != nil {
		t.Fatalf("reanchorPhrasePlanItems() error = %v", err)
	}
	got := plan.Items[0]
	if got.StartUSValue() != 0 || got.EndUSValue() != 1_500_000 {
		t.Fatalf("chain parent window = [%d,%d), want exact child envelope [0,1500000)", got.StartUSValue(), got.EndUSValue())
	}
	if err := capmodel.ValidateChainItem(got); err != nil {
		t.Fatalf("reanchored chain is invalid: %v", err)
	}
}

func TestMaterializeExplicitPhraseRequestsSkipsEntityCardCollision(t *testing.T) {
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{{
		ID: "entity-card", SceneID: "scene-1", Kind: "entity_card", StartUS: 2_400_000, DurationUS: 700_000,
	}}}
	result := &contract.GenerateResult{
		SourceLanguage: "en",
		Scenes: []contract.Scene{{
			ID: "scene-1", Text: map[contract.Language]string{"en": "second phrase"},
			Annotations: &scriptpkg.SceneAnnotations{Language: "en", ImportantPhrases: []scriptpkg.AnnotationSpan{{Text: "second phrase", Score: 1}}},
		}},
		ResolvedScenes: []contract.ResolvedScene{{ID: "scene-1", TimelineStartUS: 2_000_000}},
	}
	result.SceneSpeechTimings = []capabilityaudio.SceneSpeechTiming{{SceneID: "scene-1", Words: []capabilityaudio.SpeechWordTiming{
		{Text: "second", StartUS: 500_000, EndUS: 700_000}, {Text: "phrase", StartUS: 700_000, EndUS: 900_000},
	}}}

	materializeExplicitPhraseRequests(plan, result, "en", 5)
	if len(plan.Items) != 1 || plan.Items[0].Kind != "entity_card" {
		t.Fatalf("items = %+v, wanted colliding phrase omitted", plan.Items)
	}
}

// TestReanchorPhrasePlanItemsStillCutsToCertifiedWords keeps the primary
// behaviour intact: a phrase that IS present in the certified timing is
// re-cut to the spoken words, so degradation only applies to the unmatched
// case.
func TestReanchorPhrasePlanItemsStillCutsToCertifiedWords(t *testing.T) {
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{{
		ID:         "phrase-anchored",
		SceneID:    "scene-01",
		Kind:       "text_phrase",
		TemplateID: "IMPORTANT_PHRASE",
		Text:       "causa effetto",
		StartUS:    5_000_000,
		DurationUS: 1_000_000,
	}}}
	result := &contract.GenerateResult{}
	result.SceneSpeechTimings = []capabilityaudio.SceneSpeechTiming{{
		SceneID: "scene-01",
		Words: []capabilityaudio.SpeechWordTiming{
			{Text: "prima", StartUS: 0, EndUS: 200_000},
			{Text: "causa", StartUS: 200_000, EndUS: 450_000},
			{Text: "effetto", StartUS: 450_000, EndUS: 800_000},
		},
	}}

	if err := reanchorPhrasePlanItems(plan, result); err != nil {
		t.Fatalf("reanchorPhrasePlanItems() error = %v", err)
	}
	item := plan.Items[0]
	if item.StartUS != 200_000 || item.DurationUS != 600_000 {
		t.Fatalf("window = [%d,+%d], want [200000,+600000]", item.StartUS, item.DurationUS)
	}
	if _, degraded := item.Params["phrase_anchor_reason"]; degraded {
		t.Fatalf("anchored phrase must not carry a degradation reason: %+v", item.Params)
	}
}
