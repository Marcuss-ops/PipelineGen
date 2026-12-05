package renderqueue

import (
	"encoding/json"
	"strings"
	"testing"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
)

// attachmentEntityPlan is the smallest plan that exercises the standalone
// bridge: one entity image whose date the planner folded into
// `params.attachments`.
func attachmentEntityPlan() capmodel.OverlayPlan {
	item := capmodel.OverlayItem{
		ID: "entity-tim", SceneID: "scene-01", Kind: "image", TemplateID: "IMAGE_OVERLAY",
		StartUS: 5_000_000, DurationUS: 2_000_000,
		EntityID: "person:tim-cook",
		AssetRefs: []capmodel.OverlayAssetRef{{
			AssetID: "tim-cook", SHA256: strings.Repeat("a", 64),
			MediaType: "image/jpeg", URL: "assets/tim-cook.jpg",
		}},
		Params: map[string]any{
			"width": 420.0, "height": 500.0,
			"attachments": []any{map[string]any{
				"attachment_id": "entity-tim-date-1",
				"role":          "date",
				"value":         "1955",
				"position":      "auto",
				"evidence":      map[string]any{"text": "1955", "start_us": int64(0), "duration_us": int64(500_000)},
			}},
		},
	}
	return capmodel.OverlayPlan{
		SchemaVersion:                capmodel.SchemaVersionPlan,
		PlanID:                       "test-editorial-attachment",
		VideoID:                      "test-editorial-attachment",
		Width:                        1280,
		Height:                       720,
		FPSNum:                       24,
		FPSDen:                       1,
		DurationMS:                   10_000,
		EditorialCompositionsEnabled: true,
		Items:                        []capmodel.OverlayItem{item},
	}
}

// attachmentChainPlan is a fused image chain with the planner-folded date on
// the requested segment. Segment windows are absolute, as the planner emits
// them.
func attachmentChainPlan(chainCamera string, attachmentSegment int) capmodel.OverlayPlan {
	timParams := map[string]any{"width": 820.0, "height": 820.0, "position_x": 0.0, "position_y": 0.0}
	graceParams := map[string]any{"width": 820.0, "height": 820.0, "position_x": 0.0, "position_y": 0.0}
	attachment := map[string]any{
		"attachment_id": "entity-tim-date-1",
		"role":          "date",
		"value":         "1955",
		"position":      "auto",
	}
	if attachmentSegment == 1 {
		graceParams["attachments"] = []any{attachment}
	} else {
		timParams["attachments"] = []any{attachment}
	}
	segments := []capmodel.ChainSegment{
		{
			Kind: "entity_image", TemplateID: "IMAGE_ENTITY", Text: "Tim Cook", EntityID: "person:tim-cook",
			StartUS: 5_000_000, DurationUS: 2_000_000, AssetID: "tim-cook",
			Assets: []capmodel.OverlayAssetRef{{
				AssetID: "tim-cook", SHA256: strings.Repeat("a", 64),
				MediaType: "image/jpeg", URL: "assets/tim-cook.jpg",
			}},
			Params: timParams,
		},
		{
			Kind: "entity_image", TemplateID: "IMAGE_ENTITY", Text: "Grace Hopper", EntityID: "person:grace-hopper",
			StartUS: 7_500_000, DurationUS: 2_000_000, AssetID: "grace-hopper",
			Assets: []capmodel.OverlayAssetRef{{
				AssetID: "grace-hopper", SHA256: strings.Repeat("c", 64),
				MediaType: "image/jpeg", URL: "assets/grace-hopper.jpg",
			}},
			Params: graceParams,
		},
	}
	params := map[string]any{"chain_segments": segments}
	if chainCamera != "" {
		params["chain_camera"] = chainCamera
	}
	item := capmodel.OverlayItem{
		ID: "chain-entity", SceneID: "scene-01", Kind: capmodel.KindImageChain, TemplateID: capmodel.TemplateImageChain,
		StartUS: 5_000_000, DurationUS: 4_500_000, StartMs: 5_000, EndMs: 9_500,
		Params: params,
	}
	plan := attachmentEntityPlan()
	plan.PlanID = "test-editorial-chain-attachment"
	plan.VideoID = plan.PlanID
	plan.Items = []capmodel.OverlayItem{item}
	return plan
}

type decodedAttachmentComposition struct {
	SchemaVersion string `json:"schema_version"`
	CompositionID string `json:"composition_id"`
	SceneID       string `json:"scene_id"`
	Window        struct {
		StartUS    int64 `json:"start_us"`
		DurationUS int64 `json:"duration_us"`
	} `json:"window"`
	Members []struct {
		MemberID    string           `json:"member_id"`
		Kind        string           `json:"kind"`
		StartUS     int64            `json:"start_us"`
		DurationUS  int64            `json:"duration_us"`
		EntityID    string           `json:"entity_id"`
		Attachments []map[string]any `json:"attachments"`
	} `json:"members"`
}

func decodeAttachmentComposition(t *testing.T, raw json.RawMessage) decodedAttachmentComposition {
	t.Helper()
	var composition decodedAttachmentComposition
	if err := json.Unmarshal(raw, &composition); err != nil {
		t.Fatalf("decode emitted composition: %v", err)
	}
	if len(composition.Members) != 1 {
		t.Fatalf("composition members = %d, want exactly the parent card", len(composition.Members))
	}
	return composition
}

func TestSeparateOverlayItemPlanEmitsEntityAttachmentComposition(t *testing.T) {
	plan := attachmentEntityPlan()
	child, _, err := separateOverlayItemPlan(plan, plan.Items[0], 0)
	if err != nil {
		t.Fatalf("child plan: %v", err)
	}
	if len(plan.EditorialCompositions) != 0 {
		t.Fatalf("the parent plan must stay untouched, got %d compositions", len(plan.EditorialCompositions))
	}
	if len(child.EditorialCompositions) != 1 {
		t.Fatalf("child compositions = %d, want the entity attachment sidecar", len(child.EditorialCompositions))
	}
	composition := decodeAttachmentComposition(t, child.EditorialCompositions[0])
	if composition.CompositionID != "entity-attachments:entity-tim" {
		t.Fatalf("composition id = %q", composition.CompositionID)
	}
	if composition.SchemaVersion != editorialAttachmentCompositionSchemaV1 || composition.SceneID != "scene-01" {
		t.Fatalf("composition envelope = %+v", composition)
	}
	// The child clip is the spoken window plus the per-item tail, rebased to 0:
	// the composition must use the same clock the renderer sees.
	if composition.Window.StartUS != 0 || composition.Window.DurationUS != 4_000_000 {
		t.Fatalf("composition window = %d..%d, want 0..4000000 child-local", composition.Window.StartUS, composition.Window.DurationUS)
	}
	member := composition.Members[0]
	if member.MemberID != "entity-tim" || member.Kind != entityAttachmentMemberKind || member.EntityID != "person:tim-cook" {
		t.Fatalf("member identity = %+v", member)
	}
	if member.StartUS != 0 || member.DurationUS != 4_000_000 {
		t.Fatalf("member window = %d..%d, want the child clip", member.StartUS, member.DurationUS)
	}
	if len(member.Attachments) != 1 {
		t.Fatalf("member attachments = %v", member.Attachments)
	}
	attachment := member.Attachments[0]
	if attachment["role"] != "date" || attachment["value"] != "1955" || attachment["position"] != "auto" {
		t.Fatalf("attachment = %+v", attachment)
	}
	if _, leaked := attachment["evidence"]; leaked {
		t.Fatalf("grounded evidence is planner metadata and must not reach the renderer wire: %+v", attachment)
	}
}

func TestSeparateOverlayItemPlanEmitsPerSegmentChainAttachmentComposition(t *testing.T) {
	plan := attachmentChainPlan("", 0)
	child, _, err := separateOverlayItemPlan(plan, plan.Items[0], 0)
	if err != nil {
		t.Fatalf("child plan: %v", err)
	}
	if len(child.EditorialCompositions) != 1 {
		t.Fatalf("child compositions = %d, want one sidecar for the segment carrying the date", len(child.EditorialCompositions))
	}
	composition := decodeAttachmentComposition(t, child.EditorialCompositions[0])
	// The child rebases the chain to zero, so segment 0 starts at 0 and the
	// composition must address the renderer's per-segment identity.
	if composition.CompositionID != "entity-attachments:chain-entity:seg0" {
		t.Fatalf("composition id = %q", composition.CompositionID)
	}
	// A chain keeps its full span as the child clip (no per-item tail).
	if composition.Window.StartUS != 0 || composition.Window.DurationUS != 4_500_000 {
		t.Fatalf("composition window = %d..%d, want 0..4500000", composition.Window.StartUS, composition.Window.DurationUS)
	}
	member := composition.Members[0]
	if member.MemberID != "chain-entity:seg0" || member.EntityID != "person:tim-cook" {
		t.Fatalf("member identity = %+v", member)
	}
	if member.StartUS != 0 || member.DurationUS != 2_000_000 {
		t.Fatalf("segment member window = %d..%d, want the rebased segment 0..2000000", member.StartUS, member.DurationUS)
	}
	if len(member.Attachments) != 1 || member.Attachments[0]["value"] != "1955" {
		t.Fatalf("segment attachments = %+v", member.Attachments)
	}
}

// A date folded onto the second card must address that card's segment and use
// the segment's rebased window, not the chain's.
func TestChainAttachmentCompositionTargetsTheSecondSegment(t *testing.T) {
	plan := attachmentChainPlan("", 1)
	child, _, err := separateOverlayItemPlan(plan, plan.Items[0], 0)
	if err != nil {
		t.Fatalf("child plan: %v", err)
	}
	if len(child.EditorialCompositions) != 1 {
		t.Fatalf("child compositions = %d, want one sidecar for the second segment", len(child.EditorialCompositions))
	}
	composition := decodeAttachmentComposition(t, child.EditorialCompositions[0])
	if composition.CompositionID != "entity-attachments:chain-entity:seg1" {
		t.Fatalf("composition id = %q", composition.CompositionID)
	}
	member := composition.Members[0]
	if member.MemberID != "chain-entity:seg1" || member.EntityID != "person:grace-hopper" {
		t.Fatalf("second segment member = %+v", member)
	}
	// Absolute 7.5s minus the 5s chain start: the second card is 2.5s into the
	// child clip, still 2s long.
	if member.StartUS != 2_500_000 || member.DurationUS != 2_000_000 {
		t.Fatalf("second segment window = %d..%d, want 2500000..4500000 rebased", member.StartUS, member.StartUS+member.DurationUS)
	}
}

// A camera-pan chain is no longer excluded: the renderer pins the attachment to
// its own segment instead of a resting card, so the sidecar is emitted on the
// same terms as the handoff choreography.
func TestChainAttachmentCompositionFollowsCameraPanSegments(t *testing.T) {
	cases := []struct {
		name     string
		segment  int
		memberID string
		startUS  int64
	}{
		{"first segment", 0, "chain-entity:seg0", 0},
		{"second segment", 1, "chain-entity:seg1", 2_500_000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := attachmentChainPlan("image_group_camera_pan_right", tc.segment)
			child, _, err := separateOverlayItemPlan(plan, plan.Items[0], 0)
			if err != nil {
				t.Fatalf("child plan: %v", err)
			}
			if len(child.EditorialCompositions) != 1 {
				t.Fatalf("child compositions = %d, want one sidecar for the pan segment", len(child.EditorialCompositions))
			}
			composition := decodeAttachmentComposition(t, child.EditorialCompositions[0])
			if composition.CompositionID != "entity-attachments:"+tc.memberID {
				t.Fatalf("composition id = %q", composition.CompositionID)
			}
			member := composition.Members[0]
			if member.MemberID != tc.memberID {
				t.Fatalf("pan segment member = %+v", member)
			}
			// The segment keeps its own rebased window: the value lives exactly as
			// long as that card is the one on stage.
			if member.StartUS != tc.startUS || member.DurationUS != 2_000_000 {
				t.Fatalf("pan segment window = %d..%d", member.StartUS, member.StartUS+member.DurationUS)
			}
		})
	}
	// The legacy fly-under value is the handoff choreography, not a pan.
	plan := attachmentChainPlan("fly_under_fade", 0)
	child, _, err := separateOverlayItemPlan(plan, plan.Items[0], 0)
	if err != nil {
		t.Fatalf("handoff child plan: %v", err)
	}
	if len(child.EditorialCompositions) != 1 {
		t.Fatalf("handoff chain compositions = %d, want the segment sidecar", len(child.EditorialCompositions))
	}
}

// TestPerItemChildPlanKeepsOnlyCompositionsThatNameItsItem pins the child
// filter. The per-item path copies the parent plan, so an inherited
// micro-summary (whose member names a scene, not an item) used to lower again
// inside every clip; only sidecars that name the child item or its segments may
// travel.
func TestPerItemChildPlanKeepsOnlyCompositionsThatNameItsItem(t *testing.T) {
	plan := attachmentEntityPlan()
	summary := json.RawMessage(`{"schema_version":"editorial_composition.v1","composition_id":"summary-scene-01","scene_id":"scene-01","window":{"start_us":0,"duration_us":10000000},"members":[{"member_id":"scene-01-micro-summary","kind":"summary","start_us":1000000,"duration_us":3000000,"reveal":"progressive","points":[{"text":"one","start_us":1000000,"duration_us":1000000},{"text":"two","start_us":2500000,"duration_us":1500000}]}]}`)
	otherEntity := json.RawMessage(`{"schema_version":"editorial_composition.v1","composition_id":"entity-attachments:other","scene_id":"scene-01","window":{"start_us":0,"duration_us":1000000},"members":[{"member_id":"other","kind":"entity","start_us":0,"duration_us":1000000,"entity_id":"person:other","attachments":[{"role":"date","value":"1969"}]}]}`)
	plan.EditorialCompositions = []json.RawMessage{summary, otherEntity}

	child, _, err := separateOverlayItemPlan(plan, plan.Items[0], 0)
	if err != nil {
		t.Fatalf("child plan: %v", err)
	}
	if len(child.EditorialCompositions) != 1 {
		t.Fatalf("child compositions = %d, want only the sidecar for this item", len(child.EditorialCompositions))
	}
	if composition := decodeAttachmentComposition(t, child.EditorialCompositions[0]); composition.CompositionID != "entity-attachments:entity-tim" {
		t.Fatalf("child kept composition %q, want its own entity sidecar", composition.CompositionID)
	}
	// The parent still owns the unfiltered set: filtering is a child-local view.
	if len(plan.EditorialCompositions) != 2 {
		t.Fatalf("parent compositions = %d, want them untouched", len(plan.EditorialCompositions))
	}
}

func TestEditorialCompositionsForItemKeepsMatchingSidecars(t *testing.T) {
	matching := json.RawMessage(`{"schema_version":"editorial_composition.v1","members":[{"member_id":"entity-tim"}]}`)
	segment := json.RawMessage(`{"schema_version":"editorial_composition.v1","members":[{"member_id":"chain-entity:seg1"}]}`)
	unrelated := json.RawMessage(`{"schema_version":"editorial_composition.v1","members":[{"member_id":"scene-01-micro-summary"}]}`)
	kept := editorialCompositionsForItem([]json.RawMessage{unrelated, matching, segment}, "chain-entity")
	if len(kept) != 1 || string(kept[0]) != string(segment) {
		t.Fatalf("kept = %s, want only the segment sidecar for chain-entity", kept)
	}
	kept = editorialCompositionsForItem([]json.RawMessage{unrelated, matching}, "entity-tim")
	if len(kept) != 1 || string(kept[0]) != string(matching) {
		t.Fatalf("kept = %s, want the item sidecar", kept)
	}
	if got := editorialCompositionsForItem([]json.RawMessage{unrelated}, ""); got != nil {
		t.Fatalf("an empty item id must keep nothing, got %s", got)
	}
}

func TestEntityAttachmentCompositionRequiresTheExplicitOptIn(t *testing.T) {
	plan := attachmentEntityPlan()
	plan.EditorialCompositionsEnabled = false
	child, _, err := separateOverlayItemPlan(plan, plan.Items[0], 0)
	if err != nil {
		t.Fatalf("child plan: %v", err)
	}
	if len(child.EditorialCompositions) != 0 {
		t.Fatalf("a plan without the opt-in must stay free of editorial sidecars: %+v", child.EditorialCompositions)
	}
}

func TestEntityAttachmentCompositionSkipsUnrenderableParents(t *testing.T) {
	base := attachmentEntityPlan().Items[0]
	for name, mutate := range map[string]func(*capmodel.OverlayItem){
		"no entity identity": func(item *capmodel.OverlayItem) { item.EntityID = "" },
		"no parent image":    func(item *capmodel.OverlayItem) { item.AssetRefs = nil; item.ImageLayers = nil },
		"no scene":           func(item *capmodel.OverlayItem) { item.SceneID = "" },
		"text item":          func(item *capmodel.OverlayItem) { item.Kind = "text_phrase" },
		"chain without segments": func(item *capmodel.OverlayItem) {
			item.Kind = capmodel.KindImageChain
			item.Params = nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			item := base
			mutate(&item)
			if compositions, err := entityAttachmentCompositions(item, 4_000_000); err != nil || len(compositions) != 0 {
				t.Fatalf("item must not emit a sidecar: compositions=%d err=%v", len(compositions), err)
			}
		})
	}
}

// A text-only entity card is a typed parent even without an acquired portrait:
// the renderer places the value around the card's measured text box.
func TestEntityAttachmentCompositionSupportsTextEntityCard(t *testing.T) {
	item := attachmentEntityPlan().Items[0]
	item.Kind = string(capmodel.KindEntityCard)
	item.TemplateID = "PERSON"
	item.Text = "2025 Donald Trump"
	item.AssetRefs = nil
	item.ImageLayers = nil
	compositions, err := entityAttachmentCompositions(item, 4_000_000)
	if err != nil {
		t.Fatalf("text entity attachment composition: %v", err)
	}
	if len(compositions) != 1 {
		t.Fatalf("a text entity card with a folded date must emit one sidecar, got %d", len(compositions))
	}
	composition := decodeAttachmentComposition(t, compositions[0].Raw)
	if composition.Members[0].EntityID != "person:tim-cook" || len(composition.Members[0].Attachments) != 1 {
		t.Fatalf("text entity sidecar lost its identity or attachment: %+v", composition.Members[0])
	}
}

func TestEntityAttachmentCompositionFailsClosedOnUnsupportedAttachments(t *testing.T) {
	for name, attachment := range map[string]map[string]any{
		"caption role":        {"role": "caption", "value": "caption"},
		"metric without unit": {"role": "metric", "value": "70"},
		"missing value":       {"role": "date"},
		"bad position":        {"role": "date", "value": "1955", "position": "diagonal"},
	} {
		t.Run(name, func(t *testing.T) {
			item := attachmentEntityPlan().Items[0]
			item.Params = map[string]any{"width": 420.0, "height": 500.0, "attachments": []any{attachment}}
			if compositions, err := entityAttachmentCompositions(item, 4_000_000); err == nil || len(compositions) != 0 {
				t.Fatalf("unsupported attachment must fail closed: compositions=%d err=%v", len(compositions), err)
			}
		})
	}
}

// TestEntityAttachmentCompositionKeepsMetricUnit pins the metric projection:
// the unit is required and travels as its own wire field, never concatenated
// into the value by this bridge (the renderer owns the display join).
func TestEntityAttachmentCompositionKeepsMetricUnit(t *testing.T) {
	item := attachmentEntityPlan().Items[0]
	item.Params = map[string]any{"width": 420.0, "height": 500.0, "attachments": []any{map[string]any{
		"attachment_id": "entity-tim-pop", "role": "metric", "value": "70", "unit": "million",
	}}}
	compositions, err := entityAttachmentCompositions(item, 3_000_000)
	if err != nil || len(compositions) != 1 {
		t.Fatalf("metric attachment: compositions=%d err=%v", len(compositions), err)
	}
	composition := decodeAttachmentComposition(t, compositions[0].Raw)
	attachment := composition.Members[0].Attachments[0]
	if attachment["role"] != "metric" || attachment["unit"] != "million" || attachment["value"] != "70" {
		t.Fatalf("metric attachment = %+v", attachment)
	}
	// An unauthored position is published as `auto` so the resolver never reads
	// an empty placement as a malformed one.
	if attachment["position"] != "auto" {
		t.Fatalf("metric position = %v, want auto", attachment["position"])
	}
}
