package planlint

import (
	"reflect"
	"testing"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
)

func lintItem(id, scene string, startMS, endMS int64) capmodel.OverlayItem {
	return capmodel.OverlayItem{ID: id, SceneID: scene, Kind: "entity_card", StartMs: startMS, EndMs: endMS}
}

func issueCodes(issues []LintIssue) map[string]int { return LintCodes(issues) }

// TestLintFlagsSaturatedPositionInEveryScene pins the layout invariant: a
// position that wins in every scene is not a placement decision.
func TestLintFlagsSaturatedPositionInEveryScene(t *testing.T) {
	var items []capmodel.OverlayItem
	for scene := 1; scene <= 3; scene++ {
		for i := 0; i < 3; i++ {
			item := lintItem(sceneID(scene, i), sceneName(scene), 0, 3000)
			item.Params = map[string]any{"position": "center"}
			items = append(items, item)
		}
	}
	plan := &capmodel.OverlayPlan{Items: items}
	issues := LintOverlayPlan(plan, LintPolicy{})
	if issueCodes(issues)[LintPositionSaturated] == 0 {
		t.Fatalf("saturated layout not flagged: %+v", issues)
	}
	if len(LintErrors(issues)) == 0 {
		t.Fatal("a layout saturated in every scene must block the render")
	}
}

func TestLintAllowsSequentialCenterCardsAcrossScenes(t *testing.T) {
	var items []capmodel.OverlayItem
	for scene := 1; scene <= 3; scene++ {
		for i := 0; i < 3; i++ {
			start := int64(i * 4000)
			item := lintItem(sceneID(scene, i), sceneName(scene), start, start+3000)
			item.Kind = "text_phrase"
			item.Params = map[string]any{"position": "center"}
			items = append(items, item)
		}
	}
	issues := LintOverlayPlan(&capmodel.OverlayPlan{Items: items}, LintPolicy{})
	for _, issue := range issues {
		if issue.Code == LintPositionSaturated && issue.Severity != lintSeverityWarning {
			t.Fatalf("sequential center cards must not block the render: %+v", issue)
		}
	}
}

func TestLintKeepsSingleSceneSaturationAsWarning(t *testing.T) {
	var items []capmodel.OverlayItem
	for i := 0; i < 4; i++ {
		item := lintItem(sceneID(1, i), "s01", 0, 3000)
		item.Params = map[string]any{"position": "center"}
		items = append(items, item)
	}
	items = append(items,
		capmodel.OverlayItem{ID: "x", SceneID: "s02", Kind: "entity_card", EndMs: 3000, Params: map[string]any{"position": "left"}},
		capmodel.OverlayItem{ID: "y", SceneID: "s02", Kind: "entity_card", EndMs: 3000, Params: map[string]any{"position": "right"}},
	)
	issues := LintOverlayPlan(&capmodel.OverlayPlan{Items: items}, LintPolicy{})
	for _, issue := range issues {
		if issue.Code == LintPositionSaturated && issue.Severity != lintSeverityWarning {
			t.Fatalf("single-scene saturation must stay a warning: %+v", issue)
		}
	}
}

func TestLintFlagsShortCardTextOverflowAndTemplateMismatch(t *testing.T) {
	short := lintItem("a", "s01", 0, 700)
	short.Text = "Breve"
	overflow := lintItem("b", "s01", 1000, 3000)
	overflow.Text = "una frase davvero molto lunga che non entra in due secondi di schermo"
	phrase := lintItem("c", "s01", 4000, 9000)
	phrase.TemplateID = "short-phrase-01"
	phrase.Text = "una due tre quattro cinque sei sette otto nove dieci"

	issues := issueCodes(LintOverlayPlan(&capmodel.OverlayPlan{Items: []capmodel.OverlayItem{short, overflow, phrase}}, LintPolicy{}))
	for _, code := range []string{LintCardTooShort, LintTextOverflow, LintPhraseTemplateMismatch} {
		if issues[code] == 0 {
			t.Fatalf("%s not reported: %v", code, issues)
		}
	}
}

func TestLintFlagsSoundCueWithoutAsset(t *testing.T) {
	item := lintItem("a", "s01", 0, 2000)
	item.SoundEffect = &capmodel.OverlaySoundEffect{DurationMS: 400}
	issues := issueCodes(LintOverlayPlan(&capmodel.OverlayPlan{Items: []capmodel.OverlayItem{item}}, LintPolicy{}))
	if issues[LintSFXFamilyEmpty] == 0 {
		t.Fatalf("sound cue without asset not reported: %v", issues)
	}
	if len(LintErrors(LintOverlayPlan(&capmodel.OverlayPlan{Items: []capmodel.OverlayItem{item}}, LintPolicy{}))) == 0 {
		t.Fatal("an unresolved sound cue must block the render")
	}
}

func TestLintFlagsOverlapAndGap(t *testing.T) {
	first := lintItem("a", "s01", 0, 3000)
	first.GroupID = "g1"
	first.AssetRefs = []capmodel.OverlayAssetRef{{AssetID: "x", SHA256: "aa"}}
	second := lintItem("b", "s01", 1000, 4000)
	second.AssetRefs = []capmodel.OverlayAssetRef{{AssetID: "y", SHA256: "bb"}}
	third := lintItem("c", "s01", 4200, 6000)

	issues := LintOverlayPlan(&capmodel.OverlayPlan{Items: []capmodel.OverlayItem{first, second, third}}, LintPolicy{GapCooldownMS: 1000})
	codes := issueCodes(issues)
	if codes[LintOverlap] == 0 {
		t.Fatalf("overlap not reported: %v", codes)
	}
	if codes[LintGapViolation] == 0 {
		t.Fatalf("gap violation not reported: %v", codes)
	}
}

func TestLintRequiresOverlaysWhenRequested(t *testing.T) {
	issues := LintOverlayPlan(&capmodel.OverlayPlan{}, LintPolicy{Required: true})
	if len(issues) != 1 || issues[0].Code != LintZeroItemsWithRequests {
		t.Fatalf("issues = %+v, want %s", issues, LintZeroItemsWithRequests)
	}
}

func TestLintNeverMutatesThePlan(t *testing.T) {
	item := lintItem("a", "s01", 0, 500)
	item.Text = "una frase che occupa troppo spazio"
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{item}}
	before := deepCopyPlan(plan)
	_ = LintOverlayPlan(plan, LintPolicy{Required: true})
	if !reflect.DeepEqual(before, plan) {
		t.Fatal("lint mutated the overlay plan")
	}
}

func sceneID(scene, i int) string { return sceneName(scene) + "-item-" + itoa(i) }
func sceneName(scene int) string  { return "s0" + itoa(scene) }
func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var digits []byte
	for v > 0 {
		digits = append([]byte{byte('0' + v%10)}, digits...)
		v /= 10
	}
	return string(digits)
}

func deepCopyPlan(plan *capmodel.OverlayPlan) *capmodel.OverlayPlan {
	copied := *plan
	copied.Items = make([]capmodel.OverlayItem, len(plan.Items))
	for i, item := range plan.Items {
		copied.Items[i] = item
		if item.Params != nil {
			copied.Items[i].Params = make(map[string]any, len(item.Params))
			for k, v := range item.Params {
				copied.Items[i].Params[k] = v
			}
		}
	}
	return &copied
}
