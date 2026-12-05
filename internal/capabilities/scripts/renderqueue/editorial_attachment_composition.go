package renderqueue

// editorial_attachment_composition.go projects the planner's typed date/metric
// attachments onto the editorial composition sidecar the renderer consumes.
//
// BrainRust's `attach_dates_to_entities` (ED-12/ED-14) hangs a date the
// transcript states next to an entity on that entity card and removes the
// standalone TIMELINE_DATE_CARD, so the value reaches the plan only as
// `item.params.attachments` (on the card, or on a `chain_segments[]` entry once
// the card fused into a chain). RenderingGen ignores that param: it lowers
// attachments exclusively from `editorial_compositions`, where the safe-area
// resolver places them around the parent image. Nothing bridged the two, so
// every attached date vanished from the rendered video.
//
// The bridge lives HERE, on the per-item child plan, and not on the parent
// plan, for two reasons:
//
//   - `EnqueueChrononPlanItems` is the production overlay path: every item is
//     rendered as its own child plan rebased to time zero. A composition with
//     absolute plan microseconds would escape the rebased item window and the
//     renderer would reject the whole child.
//   - The child already carries exactly one item, so the composition's parent
//     is unambiguous and its window is that clip.
//
// A fused chain is addressed per segment: RenderingGen names each segment
// `<chain-item-id>:seg<index>` and lowers attachments per segment against that
// segment's own image and window.

import (
	"encoding/json"
	"fmt"
	"strings"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
)

// editorialAttachmentCompositionSchemaV1 is the sidecar version RenderingGen
// decodes. It is the same string the shared contract publishes; restating it
// here is what lets this package emit a document the worker accepts without
// depending on the worker module.
const editorialAttachmentCompositionSchemaV1 = "editorial_composition.v1"

// entityAttachmentMemberKind is the one member kind this bridge emits: a typed
// attachment hangs from an entity card, never from a standalone beat.
const entityAttachmentMemberKind = "entity"

// chainSegmentMemberIDSuffix separates a chain item's id from the segment index
// in the renderer identity. It must match RenderingGen's
// `chainSegmentID`/`resolveChainSegment` spelling exactly.
const chainSegmentMemberIDSuffix = ":seg"

// chainSegmentMemberID is the identity RenderingGen assigns to chain segment
// `index` of `chainID`.
func chainSegmentMemberID(chainID string, index int) string {
	return fmt.Sprintf("%s%s%d", chainID, chainSegmentMemberIDSuffix, index)
}

// editorialAttachmentRoles are the roles the renderer's final text lowering
// admits. `caption` is rejected there today ("not yet a supported final text
// role") and is refused here with the same meaning instead of producing a
// sidecar the worker would fail on.
var editorialAttachmentRoles = map[string]bool{
	"date":   true,
	"metric": true,
}

// editorialAttachmentPositions mirrors the published placement vocabulary.
// Empty means "auto", which is also how BrainRust writes a folded date.
var editorialAttachmentPositions = map[string]bool{
	"":      true,
	"auto":  true,
	"above": true,
	"below": true,
	"left":  true,
	"right": true,
	"badge": true,
}

// editorialAttachmentHostKinds are the kinds whose lowering draws the parent
// image an attachment can hang from. "image" and "entity_group" are the
// producer/worker spellings with no PipelineGen kind constant of their own;
// every other entry is the shared kind vocabulary.
var editorialAttachmentHostKinds = map[string]bool{
	"image":                           true,
	"entity_group":                    true,
	string(capmodel.KindImagePopup):   true,
	string(capmodel.KindEntityImage):  true,
	string(capmodel.KindProduct):      true,
	string(capmodel.KindLogo):         true,
	string(capmodel.KindEntityCard):   true,
	string(capmodel.KindOrganization): true,
	string(capmodel.KindLocation):     true,
	string(capmodel.KindConcept):      true,
	string(capmodel.KindLowerThird):   true,
}

// editorialAttachmentWire is the renderer's attachment fields, and only those.
// BrainRust's planner value also carries grounded `evidence` and an `anchor`;
// the composition decoder rejects unknown fields, so the sidecar must be a
// projection and never a copy of the params entry.
type editorialAttachmentWire struct {
	AttachmentID string `json:"attachment_id,omitempty"`
	Role         string `json:"role"`
	Value        string `json:"value"`
	Unit         string `json:"unit,omitempty"`
	Position     string `json:"position,omitempty"`
	MotionID     string `json:"motion_id,omitempty"`
}

type editorialAttachmentWindow struct {
	StartUS    int64 `json:"start_us"`
	DurationUS int64 `json:"duration_us"`
}

type editorialEntityMember struct {
	MemberID    string                    `json:"member_id"`
	Kind        string                    `json:"kind"`
	StartUS     int64                     `json:"start_us"`
	DurationUS  int64                     `json:"duration_us"`
	EntityID    string                    `json:"entity_id"`
	Attachments []editorialAttachmentWire `json:"attachments"`
}

type editorialAttachmentCompositionDocument struct {
	SchemaVersion string                    `json:"schema_version"`
	CompositionID string                    `json:"composition_id"`
	SceneID       string                    `json:"scene_id"`
	Window        editorialAttachmentWindow `json:"window"`
	Members       []editorialEntityMember   `json:"members"`
}

// attachmentCandidate is the parent (a standalone item or one chain segment)
// one derived composition describes.
type attachmentCandidate struct {
	MemberID   string
	SceneID    string
	Kind       string
	EntityID   string
	StartUS    int64
	DurationUS int64
	HasImage   bool
	HasText    bool
	Params     map[string]any
}

// derivedAttachmentComposition pairs the emitted sidecar with the member it
// names, so the caller can keep a producer-emitted sidecar authoritative.
type derivedAttachmentComposition struct {
	MemberID string
	Raw      json.RawMessage
}

// appendEntityAttachmentComposition adds the entity sidecars for one child
// plan. It mutates only `child`; every slice is copied, so concurrent child
// builds never share an append backing array.
func appendEntityAttachmentComposition(parent, child *capmodel.OverlayPlan, source capmodel.OverlayItem, windowUS int64) error {
	if parent == nil || child == nil || !child.EditorialCompositionsEnabled {
		return nil
	}
	// A summary host is not an entity: its sidecar needs a child-local rebase
	// (absolute points cannot survive the clip split). Keep the branches apart
	// so a summary can never inherit entity attachments.
	if source.Kind == capmodel.KindSummary {
		return appendEditorialSummaryComposition(child, parent.EditorialCompositions, source, windowUS)
	}
	// Only the compositions that name this item (or one of its segments)
	// belong to its clip. A child used to inherit every parent composition
	// (`child := parent`), so a micro-summary — whose member names a scene,
	// not an item — was lowered again inside EVERY per-item clip, repeating
	// its text across the whole video. A composition naming this item or its
	// segments is kept verbatim: its producer owns its timing.
	compositions := editorialCompositionsForItem(parent.EditorialCompositions, source.ID)
	derived, err := entityAttachmentCompositions(source, windowUS)
	if err != nil {
		return err
	}
	for _, composition := range derived {
		if !editorialCompositionNamesMember(compositions, composition.MemberID) {
			compositions = append(compositions, composition.Raw)
		}
	}
	child.EditorialCompositions = compositions
	return nil
}

// entityAttachmentCompositions builds the sidecars for one item. A chain has
// one per segment that carries typed attachments; every other item has at most
// one, covering its clip.
func entityAttachmentCompositions(source capmodel.OverlayItem, windowUS int64) ([]derivedAttachmentComposition, error) {
	if windowUS <= 0 {
		return nil, nil
	}
	if capmodel.IsChainItemKind(source.Kind) {
		return chainAttachmentCompositions(source, windowUS)
	}
	candidate := attachmentCandidate{
		MemberID: source.ID, SceneID: source.SceneID, Kind: source.Kind,
		EntityID: source.EntityID, StartUS: 0, DurationUS: windowUS,
		HasImage: len(source.AssetRefs) > 0 || len(source.ImageLayers) > 0,
		HasText:  strings.TrimSpace(source.Text) != "",
		Params:   source.Params,
	}
	return buildAttachmentComposition(candidate, windowUS)
}

// chainAttachmentCompositions emits one sidecar per segment that carries typed
// attachments. Segment windows are already child-local here: the caller rebased
// them before this pass.
//
// A camera-pan chain is admitted on the same terms as a handoff one: the
// renderer pins the attachment to its own segment and rides the strip with it,
// so the value never hangs from a resting card the camera has left behind.
func chainAttachmentCompositions(source capmodel.OverlayItem, windowUS int64) ([]derivedAttachmentComposition, error) {
	segments, ok := source.Segments()
	if !ok || len(segments) == 0 {
		return nil, nil
	}
	out := make([]derivedAttachmentComposition, 0, len(segments))
	for index := range segments {
		segment := segments[index]
		candidate := attachmentCandidate{
			MemberID: chainSegmentMemberID(source.ID, index), SceneID: source.SceneID,
			Kind: segment.Kind, EntityID: segment.EntityID,
			StartUS: segment.StartUS, DurationUS: segment.DurationUS,
			HasImage: len(segment.Assets) > 0 || len(segment.ImageLayers) > 0 || strings.TrimSpace(segment.AssetID) != "",
			HasText:  strings.TrimSpace(segment.Text) != "",
			Params:   segment.Params,
		}
		compositions, err := buildAttachmentComposition(candidate, windowUS)
		if err != nil {
			return nil, fmt.Errorf("chain %q segment %d: %w", source.ID, index, err)
		}
		out = append(out, compositions...)
	}
	return out, nil
}

// buildAttachmentComposition projects one candidate onto the renderer wire. An
// item that cannot host an attachment (no entity identity, no verified parent
// image, a non-image kind) yields nothing; a candidate that carries an
// attachment the worker would reject fails closed here instead.
func buildAttachmentComposition(candidate attachmentCandidate, windowUS int64) ([]derivedAttachmentComposition, error) {
	if candidate.Kind == "" || !editorialAttachmentHostKinds[strings.TrimSpace(candidate.Kind)] {
		return nil, nil
	}
	if strings.TrimSpace(candidate.MemberID) == "" || strings.TrimSpace(candidate.SceneID) == "" {
		return nil, nil
	}
	entityID := strings.TrimSpace(candidate.EntityID)
	if entityID == "" {
		return nil, nil
	}
	// A text-only entity card (no acquired portrait) is still a valid typed
	// parent: RenderingGen places the value around the card's measured text
	// box. Image kinds still require their verified image.
	textParent := candidate.HasText && strings.TrimSpace(candidate.Kind) == string(capmodel.KindEntityCard)
	if !candidate.HasImage && !textParent {
		return nil, nil
	}
	if candidate.StartUS < 0 || candidate.DurationUS <= 0 || candidate.StartUS+candidate.DurationUS > windowUS {
		return nil, fmt.Errorf("member window [%d,%d) escapes the %dus child clip", candidate.StartUS, candidate.StartUS+candidate.DurationUS, windowUS)
	}
	attachments, err := editorialAttachmentsFromParams(candidate.Params)
	if err != nil {
		return nil, fmt.Errorf("item %q attachments: %w", candidate.MemberID, err)
	}
	if len(attachments) == 0 {
		return nil, nil
	}
	document := editorialAttachmentCompositionDocument{
		SchemaVersion: editorialAttachmentCompositionSchemaV1,
		CompositionID: "entity-attachments:" + candidate.MemberID,
		SceneID:       candidate.SceneID,
		Window:        editorialAttachmentWindow{StartUS: 0, DurationUS: windowUS},
		Members: []editorialEntityMember{{
			MemberID: candidate.MemberID, Kind: entityAttachmentMemberKind,
			StartUS: candidate.StartUS, DurationUS: candidate.DurationUS,
			EntityID: entityID, Attachments: attachments,
		}},
	}
	encoded, err := json.Marshal(document)
	if err != nil {
		return nil, fmt.Errorf("encode entity attachment composition: %w", err)
	}
	return []derivedAttachmentComposition{{MemberID: candidate.MemberID, Raw: encoded}}, nil
}

// editorialAttachmentsFromParams reads the planner's typed attachments and
// projects them onto the renderer's field set. An empty or malformed list is
// not an attachment: it leaves the item untouched. A well-formed entry with an
// unsupported role, position or required unit fails closed, because the worker
// would reject the child render and the operator should see why here.
func editorialAttachmentsFromParams(params map[string]any) ([]editorialAttachmentWire, error) {
	if params == nil {
		return nil, nil
	}
	raw, ok := params["attachments"]
	if !ok || raw == nil {
		return nil, nil
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("params are not serializable: %w", err)
	}
	var values []editorialAttachmentWire
	if err := json.Unmarshal(encoded, &values); err != nil {
		return nil, fmt.Errorf("unexpected params shape: %w", err)
	}
	out := make([]editorialAttachmentWire, 0, len(values))
	for index, attachment := range values {
		role := strings.TrimSpace(attachment.Role)
		value := strings.TrimSpace(attachment.Value)
		unit := strings.TrimSpace(attachment.Unit)
		position := strings.TrimSpace(attachment.Position)
		if !editorialAttachmentRoles[role] {
			return nil, fmt.Errorf("attachment %d has unsupported role %q", index, role)
		}
		if value == "" {
			return nil, fmt.Errorf("attachment %d has no value", index)
		}
		if role == "metric" && unit == "" {
			return nil, fmt.Errorf("metric attachment %d requires a unit", index)
		}
		if !editorialAttachmentPositions[position] {
			return nil, fmt.Errorf("attachment %d has unsupported position %q", index, position)
		}
		if position == "" {
			position = "auto"
		}
		out = append(out, editorialAttachmentWire{
			AttachmentID: strings.TrimSpace(attachment.AttachmentID),
			Role:         role, Value: value, Unit: unit,
			Position: position, MotionID: strings.TrimSpace(attachment.MotionID),
		})
	}
	return out, nil
}

// editorialCompositionsForItem keeps only the compositions whose members name
// itemID or one of its chain segments. Nil is returned when none match, which
// the wire already treats as "no sidecar".
func editorialCompositionsForItem(compositions []json.RawMessage, itemID string) []json.RawMessage {
	itemID = strings.TrimSpace(itemID)
	if itemID == "" {
		return nil
	}
	var kept []json.RawMessage
	for _, raw := range compositions {
		var composition struct {
			Members []struct {
				MemberID string `json:"member_id"`
			} `json:"members"`
		}
		if err := json.Unmarshal(raw, &composition); err != nil {
			continue
		}
		for _, member := range composition.Members {
			if editorialMemberNamesItem(member.MemberID, itemID) {
				kept = append(kept, raw)
				break
			}
		}
	}
	return kept
}

// editorialCompositionNamesMember reports whether any composition already
// declares `memberID`. A planner-emitted sidecar wins over this derived one, so
// the same attachment is never lowered twice.
func editorialCompositionNamesMember(compositions []json.RawMessage, memberID string) bool {
	for _, raw := range compositions {
		var composition struct {
			Members []struct {
				MemberID string `json:"member_id"`
			} `json:"members"`
		}
		if err := json.Unmarshal(raw, &composition); err != nil {
			continue
		}
		for _, member := range composition.Members {
			if member.MemberID == memberID {
				return true
			}
		}
	}
	return false
}

// editorialMemberNamesItem reports whether memberID identifies itemID itself or
// one of its chain segments (`<itemID>:seg<index>`).
func editorialMemberNamesItem(memberID, itemID string) bool {
	if memberID == itemID {
		return true
	}
	if !strings.HasPrefix(memberID, itemID+chainSegmentMemberIDSuffix) {
		return false
	}
	index := strings.TrimPrefix(memberID, itemID+chainSegmentMemberIDSuffix)
	if index == "" {
		return false
	}
	for _, digit := range index {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}
