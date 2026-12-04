package editorialcomposition

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Experimental ED oracle: the composition contract is not wired into the
// runtime yet (see the package doc in composition.go). Keeping the oracle in
// a _test.go file preserves every test and fixture without shipping
// production code that no producer or renderer calls.

func ParseCatalog(raw []byte) (*Catalog, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var catalog Catalog
	if err := decoder.Decode(&catalog); err != nil {
		return nil, fmt.Errorf("decode motion capabilities: %w", err)
	}
	if catalog.SchemaVersion != CapabilitiesSchemaVersion {
		return nil, &Error{Code: CodeUnsupportedSchema, Path: "capabilities.schema_version", Detail: catalog.SchemaVersion}
	}
	catalog.byID = make(map[string]MotionCapability, len(catalog.Motions))
	for index, motion := range catalog.Motions {
		id := strings.TrimSpace(motion.MotionID)
		if id == "" {
			return nil, &Error{Code: CodeMissingField, Path: fmt.Sprintf("capabilities.motions[%d].motion_id", index)}
		}
		if strings.TrimSpace(motion.Target) == "" {
			return nil, &Error{Code: CodeMissingField, Path: fmt.Sprintf("capabilities.motions[%d].target", index), Detail: id}
		}
		if _, duplicate := catalog.byID[id]; duplicate {
			return nil, &Error{Code: CodeDuplicateMotion, Path: "capabilities.motions", Detail: id}
		}
		motion.MotionID = id
		catalog.byID[id] = motion
	}
	return &catalog, nil
}

// Lookup returns the declared capability of one motion id.

func (c *Catalog) Lookup(motionID string) (MotionCapability, bool) {
	if c == nil {
		return MotionCapability{}, false
	}
	capability, ok := c.byID[strings.TrimSpace(motionID)]
	return capability, ok
}

// ChainCapable reports whether a motion may join a shared-canvas link group.
// This is the replacement for the `short_phrase_` prefix rule: an unknown
// motion is not chain capable, and neither is a motion that declares
// supports_chain=false.

func (c *Catalog) ChainCapable(motionID string) bool {
	capability, ok := c.Lookup(motionID)
	return ok && capability.SupportsChain && capability.SupportsSharedCanvas
}

// HoldCapable reports whether a motion can keep its composed state while later
// members enter, and whether the requested hold fits the declared cap.

func (c *Catalog) HoldCapable(motionID string, holdUS int64) bool {
	capability, ok := c.Lookup(motionID)
	if !ok || !capability.SupportsPersistentHold {
		return false
	}
	if capability.MaxHoldUS > 0 && holdUS > capability.MaxHoldUS {
		return false
	}
	return true
}

// Len returns the number of declared motions.

func (c *Catalog) Len() int {
	if c == nil {
		return 0
	}
	return len(c.Motions)
}

func (w Window) EndUS() int64 { return w.StartUS + w.DurationUS }

// Background modes. Inheriting the previous visual state keeps one persistent
// photograph while new editorial content animates above it; the snapshot mode
// is the content-addressed fallback for independent artifacts.

func (m *MemberBase) Base() *MemberBase { return m }

// Link is the shared-choreography membership of one member.

func Decode(raw []byte) (*Composition, error) {
	var header struct {
		SchemaVersion string `json:"schema_version"`
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		return nil, fmt.Errorf("decode composition header: %w", err)
	}
	if header.SchemaVersion != SchemaVersionV1 {
		return nil, &Error{Code: CodeUnsupportedSchema, Path: "schema_version", Detail: header.SchemaVersion}
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var wire struct {
		SchemaVersion string            `json:"schema_version"`
		CompositionID string            `json:"composition_id"`
		SceneID       string            `json:"scene_id"`
		Window        Window            `json:"window"`
		Background    *Background       `json:"background,omitempty"`
		Chapter       *Chapter          `json:"chapter,omitempty"`
		Members       []json.RawMessage `json:"members"`
	}
	if err := decoder.Decode(&wire); err != nil {
		return nil, &Error{Code: CodeUnknownField, Path: "composition", Detail: err.Error()}
	}
	composition := &Composition{
		SchemaVersion: wire.SchemaVersion,
		CompositionID: wire.CompositionID,
		SceneID:       wire.SceneID,
		Window:        wire.Window,
		Background:    wire.Background,
		Chapter:       wire.Chapter,
		Members:       make([]Member, 0, len(wire.Members)),
	}
	for index, memberRaw := range wire.Members {
		member, err := decodeMember(memberRaw)
		if err != nil {
			return nil, fmt.Errorf("members[%d]: %w", index, err)
		}
		composition.Members = append(composition.Members, member)
	}
	return composition, nil
}

func decodeMember(raw json.RawMessage) (Member, error) {
	var header struct {
		Kind string `json:"kind"`
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		return nil, &Error{Code: CodeUnknownMemberKind, Path: "kind", Detail: err.Error()}
	}
	var target Member
	switch strings.TrimSpace(header.Kind) {
	case KindPhrase:
		target = &PhraseMember{}
	case KindEntity:
		target = &EntityMember{}
	case KindChart:
		target = &ChartMember{}
	case KindMap:
		target = &MapMember{}
	case KindSummary:
		target = &SummaryMember{}
	case KindDate:
		target = &DateMember{}
	default:
		return nil, &Error{Code: CodeUnknownMemberKind, Path: "kind", Detail: header.Kind}
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return nil, &Error{Code: CodeUnknownField, Path: "member", Detail: err.Error()}
	}
	return target, nil
}

// MemberByID returns the member with the given id.

func (c *Composition) MemberByID(id string) (Member, bool) {
	for _, member := range c.Members {
		if member.Base().MemberID == id {
			return member, true
		}
	}
	return nil, false
}

// MembersOfKind returns every member of the given kind in wire order.

func (c *Composition) MembersOfKind(kind string) []Member {
	out := make([]Member, 0, len(c.Members))
	for _, member := range c.Members {
		if member.Base().Kind == kind {
			out = append(out, member)
		}
	}
	return out
}

func CodeOf(err error) string {
	var contractErr *Error
	if errors.As(err, &contractErr) {
		return contractErr.Code
	}
	return ""
}

func (c *Composition) Lower(catalog *Catalog) (*Layers, error) {
	if err := c.Validate(catalog); err != nil {
		return nil, err
	}
	document := &Layers{
		SchemaVersion: LayersSchemaVersionV1,
		CompositionID: c.CompositionID,
		SceneID:       c.SceneID,
		Window:        c.Window,
		Background:    c.Background,
		Layers:        make([]Layer, 0, len(c.Members)+2),
	}
	if err := document.appendBackground(c); err != nil {
		return nil, err
	}
	ordered := append([]Member(nil), c.Members...)
	sort.SliceStable(ordered, func(i, j int) bool {
		left, right := ordered[i].Base(), ordered[j].Base()
		if left.StartUS != right.StartUS {
			return left.StartUS < right.StartUS
		}
		if left.Z != right.Z {
			return left.Z < right.Z
		}
		return left.MemberID < right.MemberID
	})
	for _, member := range ordered {
		if err := document.appendMember(member); err != nil {
			return nil, err
		}
	}
	if c.Chapter != nil && c.Chapter.Mode != ChapterOff {
		document.Layers = append(document.Layers, Layer{
			LayerID:    "chapter:" + c.CompositionID,
			Role:       LayerChapter,
			StartUS:    c.Window.StartUS,
			DurationUS: c.Chapter.DurationMS * 1000,
			Z:          ZChapter,
			Chapter:    c.Chapter,
		})
	}
	sort.SliceStable(document.Layers, func(i, j int) bool {
		left, right := document.Layers[i], document.Layers[j]
		if left.StartUS != right.StartUS {
			return left.StartUS < right.StartUS
		}
		if left.Z != right.Z {
			return left.Z < right.Z
		}
		return left.LayerID < right.LayerID
	})
	return document, nil
}

func (d *Layers) appendBackground(c *Composition) error {
	if c.Background != nil && c.Background.Mode == BackgroundSnapshot {
		asset := &AssetRef{AssetID: c.Background.Snapshot.AssetID, SHA256: c.Background.Snapshot.SHA256}
		d.Layers = append(d.Layers, Layer{
			LayerID:    "background:" + c.CompositionID,
			Role:       LayerBackground,
			StartUS:    c.Window.StartUS,
			DurationUS: c.Window.DurationUS,
			Z:          ZBackground,
			Persistent: true,
			Asset:      asset,
		})
		return nil
	}
	if c.Background != nil && c.Background.Mode == BackgroundInherit {
		d.Layers = append(d.Layers, Layer{
			LayerID:       "background:" + c.CompositionID,
			Role:          LayerBackground,
			StartUS:       c.Window.StartUS,
			DurationUS:    c.Window.DurationUS,
			Z:             ZBackground,
			Persistent:    true,
			ParentLayerID: c.Background.SourceMemberID,
		})
	}
	return nil
}

func (d *Layers) appendMember(member Member) error {
	base := member.Base()
	switch typed := member.(type) {
	case *PhraseMember:
		d.Layers = append(d.Layers, Layer{
			LayerID:    typed.MemberID,
			MemberID:   typed.MemberID,
			Role:       LayerPhrase,
			StartUS:    typed.StartUS,
			DurationUS: typed.DurationUS,
			Z:          ZEditorial + typed.Z,
			MotionID:   typed.MotionID,
			LinkGroup:  linkGroup(typed.Link),
			LinkOrder:  linkOrder(typed.Link),
			Hold:       linkHold(typed.Link),
			Persistent: typed.Persistent,
			Text:       typed.Text,
			Lane:       typed.Lane,
		})
	case *EntityMember:
		layer := Layer{
			LayerID:    typed.MemberID,
			MemberID:   typed.MemberID,
			Role:       LayerImage,
			StartUS:    typed.StartUS,
			DurationUS: typed.DurationUS,
			Z:          ZMedia + typed.Z,
			MotionID:   typed.MotionID,
			LinkGroup:  linkGroup(typed.Link),
			LinkOrder:  linkOrder(typed.Link),
			Hold:       linkHold(typed.Link),
			Persistent: typed.Persistent,
			Text:       typed.Label,
			Asset:      typed.Asset,
		}
		d.Layers = append(d.Layers, layer)
		for index, attachment := range typed.Attachments {
			layerID := fmt.Sprintf("%s#%s", typed.MemberID, attachmentKey(attachment, index))
			d.Layers = append(d.Layers, Layer{
				LayerID:       layerID,
				MemberID:      typed.MemberID,
				Role:          attachment.Role,
				StartUS:       typed.StartUS,
				DurationUS:    typed.DurationUS,
				Z:             ZEditorial + typed.Z,
				MotionID:      attachment.MotionID,
				ParentLayerID: typed.MemberID,
				Position:      attachment.Position,
				Text:          attachment.Value,
				DateValue:     dateValue(attachment),
			})
		}
	case *ChartMember:
		d.Layers = append(d.Layers, Layer{
			LayerID:    typed.MemberID,
			MemberID:   typed.MemberID,
			Role:       LayerChart,
			StartUS:    typed.StartUS,
			DurationUS: typed.DurationUS,
			Z:          ZEditorial + typed.Z,
			MotionID:   typed.MotionID,
			LinkGroup:  linkGroup(typed.Link),
			LinkOrder:  linkOrder(typed.Link),
			Hold:       linkHold(typed.Link),
			Text:       typed.Subject,
			Chart:      typed,
		})
	case *MapMember:
		d.Layers = append(d.Layers, Layer{
			LayerID:    typed.MemberID,
			MemberID:   typed.MemberID,
			Role:       LayerMap,
			StartUS:    typed.StartUS,
			DurationUS: typed.DurationUS,
			Z:          ZMedia + typed.Z,
			MotionID:   typed.MotionID,
			Text:       typed.MapType,
			Map:        typed,
		})
		for _, pin := range typed.Pins {
			if pin.Callout == nil {
				continue
			}
			d.Layers = append(d.Layers, Layer{
				LayerID:     typed.MemberID + "#pin:" + pin.PinID,
				MemberID:    typed.MemberID,
				Role:        LayerMapCallout,
				StartUS:     typed.StartUS,
				DurationUS:  typed.DurationUS,
				Z:           ZEditorial + typed.Z,
				MotionID:    pin.Callout.Choreography,
				AnchorPinID: pin.PinID,
				Asset:       pin.Callout.Asset,
				Position:    pin.Callout.Placement,
			})
		}
	case *SummaryMember:
		d.Layers = append(d.Layers, Layer{
			LayerID:    typed.MemberID,
			MemberID:   typed.MemberID,
			Role:       LayerSummary,
			StartUS:    typed.StartUS,
			DurationUS: typed.DurationUS,
			Z:          ZEditorial + typed.Z,
			MotionID:   typed.MotionID,
			Summary:    typed,
		})
	case *DateMember:
		d.Layers = append(d.Layers, Layer{
			LayerID:    typed.MemberID,
			MemberID:   typed.MemberID,
			Role:       LayerDate,
			StartUS:    typed.StartUS,
			DurationUS: typed.DurationUS,
			Z:          ZEditorial + typed.Z,
			MotionID:   typed.MotionID,
			Position:   typed.Position,
			DateValue:  typed.Value,
		})
	default:
		return &Error{Code: CodeUnknownMemberKind, Path: "members", Detail: base.Kind}
	}
	return nil
}

// MarshalLayers encodes a lowered document exactly as the corpus stores it.

func MarshalLayers(document *Layers) ([]byte, error) {
	encoded, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(encoded, '\n'), nil
}

// DecodeLayers strictly decodes a lowered document. It exists so a boundary
// test can prove the golden bytes round-trip without a renderer.

func DecodeLayers(raw []byte) (*Layers, error) {
	var header struct {
		SchemaVersion string `json:"schema_version"`
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		return nil, fmt.Errorf("decode layers header: %w", err)
	}
	if header.SchemaVersion != LayersSchemaVersionV1 {
		return nil, &Error{Code: CodeUnsupportedSchema, Path: "schema_version", Detail: header.SchemaVersion}
	}
	var document Layers
	if err := strictUnmarshal(raw, &document); err != nil {
		return nil, &Error{Code: CodeUnknownField, Path: "layers", Detail: err.Error()}
	}
	return &document, nil
}

func strictUnmarshal(raw []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

func attachmentKey(attachment Attachment, index int) string {
	if id := strings.TrimSpace(attachment.AttachmentID); id != "" {
		return id
	}
	return fmt.Sprintf("%s-%d", attachment.Role, index)
}

func dateValue(attachment Attachment) string {
	if attachment.Role == RoleDate {
		return attachment.Value
	}
	return ""
}

func linkGroup(link *Link) string {
	if link == nil {
		return ""
	}
	return link.GroupID
}

func linkOrder(link *Link) int {
	if link == nil {
		return 0
	}
	return link.Order
}

func linkHold(link *Link) string {
	if link == nil {
		return ""
	}
	return link.Hold
}

func (c *Composition) Validate(catalog *Catalog) error {
	if c == nil {
		return &Error{Code: CodeMissingField, Path: "composition"}
	}
	if catalog == nil {
		return &Error{Code: CodeCatalogMissing, Path: "capabilities"}
	}
	v := &validator{
		composition:   c,
		catalog:       catalog,
		memberIDs:     make(map[string]struct{}, len(c.Members)),
		memberKinds:   make(map[string]string, len(c.Members)),
		linkOrders:    make(map[string]map[int]string),
		persistentIDs: make(map[string]struct{}),
	}
	if err := v.validateComposition(); err != nil {
		return err
	}
	if err := v.validateMembers(); err != nil {
		return err
	}
	if err := v.validateBackground(); err != nil {
		return err
	}
	if err := v.validateCrossMemberRules(); err != nil {
		return err
	}
	return v.validateChapter()
}

func (v *validator) validateComposition() error {
	c := v.composition
	if c.SchemaVersion != SchemaVersionV1 {
		return v.fail(CodeUnsupportedSchema, "schema_version", c.SchemaVersion)
	}
	if strings.TrimSpace(c.CompositionID) == "" {
		return v.fail(CodeMissingField, "composition_id", "")
	}
	if strings.TrimSpace(c.SceneID) == "" {
		return v.fail(CodeMissingField, "scene_id", "")
	}
	if c.Window.StartUS < 0 || c.Window.DurationUS <= 0 {
		return v.fail(CodeInvalidWindow, "window", fmt.Sprintf("start=%d duration=%d", c.Window.StartUS, c.Window.DurationUS))
	}
	return nil
}

func (v *validator) validateMembers() error {
	c := v.composition
	for index, member := range c.Members {
		path := fmt.Sprintf("members[%d]", index)
		base := member.Base()
		if base == nil {
			return v.fail(CodeUnknownMemberKind, path, "")
		}
		id := strings.TrimSpace(base.MemberID)
		if id == "" {
			return v.fail(CodeMissingField, path+".member_id", "")
		}
		if _, duplicate := v.memberIDs[id]; duplicate {
			return v.fail(CodeDuplicateMember, path+".member_id", id)
		}
		v.memberIDs[id] = struct{}{}
		v.memberKinds[id] = base.Kind
		if base.DurationUS <= 0 {
			return v.fail(CodeInvalidWindow, path+".duration_us", fmt.Sprintf("%d", base.DurationUS))
		}
		if base.StartUS < c.Window.StartUS || base.StartUS+base.DurationUS > c.Window.EndUS() {
			return v.fail(CodeMemberOutsideWindow, path,
				fmt.Sprintf("[%d,%d) outside [%d,%d)", base.StartUS, base.StartUS+base.DurationUS, c.Window.StartUS, c.Window.EndUS()))
		}
		if base.Persistent {
			v.persistentIDs[id] = struct{}{}
		}
		if err := v.validateLink(base, path); err != nil {
			return err
		}
		if base.Link != nil && base.Kind == KindMap {
			return v.fail(CodeMapChainForbidden, path+".link", "a map owns the full georeferenced canvas")
		}
		if err := v.validateMotion(base.MotionID, base.Link, base.DurationUS, path); err != nil {
			return err
		}
		switch typed := member.(type) {
		case *PhraseMember:
			if err := v.validatePhrase(typed, path); err != nil {
				return err
			}
		case *EntityMember:
			if err := v.validateEntity(typed, path); err != nil {
				return err
			}
		case *ChartMember:
			if err := v.validateChart(typed, path); err != nil {
				return err
			}
		case *MapMember:
			if err := v.validateMap(typed, path); err != nil {
				return err
			}
		case *SummaryMember:
			if err := v.validateSummary(typed, path); err != nil {
				return err
			}
		case *DateMember:
			v.dateMembers++
			if err := v.validateDateMember(typed, path); err != nil {
				return err
			}
		default:
			return v.fail(CodeUnknownMemberKind, path+".kind", base.Kind)
		}
	}
	return nil
}

func (v *validator) validateLink(base *MemberBase, path string) error {
	link := base.Link
	if link == nil {
		return nil
	}
	groupID := strings.TrimSpace(link.GroupID)
	if groupID == "" {
		return v.fail(CodeMissingField, path+".link.group_id", "")
	}
	if link.Order < 1 {
		return v.fail(CodeMissingField, path+".link.order", fmt.Sprintf("%d", link.Order))
	}
	switch link.Hold {
	case HoldHandoff, HoldPersist:
	default:
		return v.fail(CodeMissingField, path+".link.hold", link.Hold)
	}
	orders, ok := v.linkOrders[groupID]
	if !ok {
		orders = make(map[int]string, 2)
		v.linkOrders[groupID] = orders
	}
	if other, duplicate := orders[link.Order]; duplicate {
		return v.fail(CodeLinkOrderDuplicate, path+".link.order", other)
	}
	orders[link.Order] = base.MemberID
	return nil
}

func (v *validator) validateMotion(motionID string, link *Link, holdUS int64, path string) error {
	motionID = strings.TrimSpace(motionID)
	if motionID == "" {
		if link != nil {
			return v.fail(CodeMissingField, path+".motion_id", "")
		}
		return nil
	}
	capability, ok := v.catalog.Lookup(motionID)
	if !ok {
		return v.fail(CodeMotionNotInCatalog, path+".motion_id", motionID)
	}
	if link != nil {
		if !capability.SupportsChain || !capability.SupportsSharedCanvas {
			return v.fail(CodeMotionNotChainCapable, path+".motion_id", motionID)
		}
		if link.Hold == HoldPersist && !v.catalog.HoldCapable(motionID, holdUS) {
			return v.fail(CodeMotionNotHoldCapable, path+".link.hold", fmt.Sprintf("%s/%dus", motionID, holdUS))
		}
	}
	return nil
}

func (v *validator) validatePhrase(member *PhraseMember, path string) error {
	if strings.TrimSpace(member.Text) == "" {
		return v.fail(CodeMissingField, path+".text", "")
	}
	switch member.Lane {
	case LaneShort, LaneLong:
	default:
		return v.fail(CodeLaneInvalid, path+".lane", member.Lane)
	}
	if member.MotionID != "" {
		capability, ok := v.catalog.Lookup(member.MotionID)
		if !ok {
			return v.fail(CodeMotionNotInCatalog, path+".motion_id", member.MotionID)
		}
		if capability.Target != TargetPhrase {
			return v.fail(CodeMotionTargetMismatch, path+".motion_id", fmt.Sprintf("%s/%s", member.MotionID, capability.Target))
		}
	}
	return nil
}

func (v *validator) validateEntity(member *EntityMember, path string) error {
	if strings.TrimSpace(member.EntityID) == "" {
		return v.fail(CodeMissingField, path+".entity_id", "")
	}
	if member.Asset != nil {
		if strings.TrimSpace(member.Asset.AssetID) == "" {
			return v.fail(CodeMissingField, path+".asset.asset_id", "")
		}
		if member.Asset.SHA256 != "" && !hex64Pattern.MatchString(member.Asset.SHA256) {
			return v.fail(CodeAssetDigestInvalid, path+".asset.sha256", member.Asset.SHA256)
		}
	}
	seenAttachments := make(map[string]struct{}, len(member.Attachments))
	for index, attachment := range member.Attachments {
		attachmentPath := fmt.Sprintf("%s.attachments[%d]", path, index)
		if id := strings.TrimSpace(attachment.AttachmentID); id != "" {
			if _, duplicate := seenAttachments[id]; duplicate {
				return v.fail(CodeAttachmentDuplicate, attachmentPath+".attachment_id", id)
			}
			seenAttachments[id] = struct{}{}
		}
		if err := v.validateAttachment(attachment, attachmentPath); err != nil {
			return err
		}
	}
	return nil
}

func (v *validator) validateAttachment(attachment Attachment, path string) error {
	switch attachment.Role {
	case RoleDate:
		if !isDateValue(attachment.Value) {
			return v.fail(CodeAttachmentValueInvalid, path+".value", attachment.Value)
		}
		v.dateAttached = true
	case RoleMetric:
		if strings.TrimSpace(attachment.Value) == "" {
			return v.fail(CodeMissingField, path+".value", "")
		}
		if strings.TrimSpace(attachment.Unit) == "" {
			return v.fail(CodeMissingField, path+".unit", "")
		}
	case RoleCaption:
		if strings.TrimSpace(attachment.Value) == "" {
			return v.fail(CodeMissingField, path+".value", "")
		}
	default:
		return v.fail(CodeAttachmentRoleUnsupported, path+".role", attachment.Role)
	}
	if attachment.Position != "" && !validPosition(attachment.Position) {
		return v.fail(CodeAttachmentPositionInvalid, path+".position", attachment.Position)
	}
	if attachment.Evidence != nil && strings.TrimSpace(attachment.Evidence.Text) == "" {
		return v.fail(CodeAttachmentEvidenceInvalid, path+".evidence.text", "")
	}
	if motionID := strings.TrimSpace(attachment.MotionID); motionID != "" {
		capability, ok := v.catalog.Lookup(motionID)
		if !ok {
			return v.fail(CodeMotionNotInCatalog, path+".motion_id", motionID)
		}
		if capability.Target != attachment.Role {
			return v.fail(CodeMotionTargetMismatch, path+".motion_id", fmt.Sprintf("%s/%s", motionID, capability.Target))
		}
	}
	return nil
}

func (v *validator) validateChart(member *ChartMember, path string) error {
	if strings.TrimSpace(member.Subject) == "" {
		return v.fail(CodeMissingField, path+".subject", "")
	}
	if strings.TrimSpace(member.Metric) == "" {
		return v.fail(CodeMissingField, path+".metric", "")
	}
	unit := strings.TrimSpace(member.Unit)
	if unit == "" {
		return v.fail(CodeChartUnitMissing, path+".unit", "a chart keeps its unit or it is not a chart")
	}
	if _, ok := certifiedChartLayouts[member.Layout]; !ok {
		return v.fail(CodeChartLayoutUnsupported, path+".layout", member.Layout)
	}
	if len(member.Series) > 0 {
		if len(member.Points) > 0 {
			return v.fail(CodeChartSeriesInvalid, path+".points", "a multi-series chart declares its points inside series")
		}
		seen := make(map[string]struct{}, len(member.Series))
		for index, series := range member.Series {
			seriesPath := fmt.Sprintf("%s.series[%d]", path, index)
			id := strings.TrimSpace(series.SeriesID)
			if id == "" {
				return v.fail(CodeChartSeriesInvalid, seriesPath+".series_id", "")
			}
			if _, duplicate := seen[id]; duplicate {
				return v.fail(CodeChartSeriesInvalid, seriesPath+".series_id", id)
			}
			seen[id] = struct{}{}
			if err := v.validatePoints(series.Points, unit, seriesPath+".points"); err != nil {
				return err
			}
		}
		return nil
	}
	if len(member.Points) == 0 {
		return v.fail(CodeChartPointsMissing, path+".points", "")
	}
	return v.validatePoints(member.Points, unit, path+".points")
}

func (v *validator) validatePoints(points []ChartPoint, unit, path string) error {
	if len(points) == 0 {
		return v.fail(CodeChartPointsMissing, path, "")
	}
	seen := make(map[string]struct{}, len(points))
	for index, point := range points {
		pointPath := fmt.Sprintf("%s[%d]", path, index)
		period := strings.TrimSpace(point.Period)
		if period == "" {
			return v.fail(CodeChartPointInvalid, pointPath+".period", "")
		}
		if point.Value == nil {
			return v.fail(CodeChartPointInvalid, pointPath+".value", "missing value")
		}
		if pointUnit := strings.TrimSpace(point.Unit); pointUnit != "" && pointUnit != unit {
			return v.fail(CodeChartPointInvalid, pointPath+".unit", fmt.Sprintf("%s != %s", pointUnit, unit))
		}
		if _, duplicate := seen[period]; duplicate {
			return v.fail(CodeChartDuplicatePeriod, pointPath+".period", period)
		}
		seen[period] = struct{}{}
	}
	return nil
}

func (v *validator) validateMap(member *MapMember, path string) error {
	if len(member.Pins) == 0 {
		return v.fail(CodeMapPinsMissing, path+".pins", "")
	}
	if member.MotionID != "" {
		capability, ok := v.catalog.Lookup(member.MotionID)
		if !ok {
			return v.fail(CodeMotionNotInCatalog, path+".motion_id", member.MotionID)
		}
		if capability.Target != TargetMap {
			return v.fail(CodeMotionTargetMismatch, path+".motion_id", fmt.Sprintf("%s/%s", member.MotionID, capability.Target))
		}
	}
	seen := make(map[string]struct{}, len(member.Pins))
	for index, pin := range member.Pins {
		pinPath := fmt.Sprintf("%s.pins[%d]", path, index)
		id := strings.TrimSpace(pin.PinID)
		if id == "" {
			return v.fail(CodeMapPinInvalid, pinPath+".pin_id", "")
		}
		if _, duplicate := seen[id]; duplicate {
			return v.fail(CodeMapPinDuplicate, pinPath+".pin_id", id)
		}
		seen[id] = struct{}{}
		if pin.Latitude < -90 || pin.Latitude > 90 || pin.Longitude < -180 || pin.Longitude > 180 {
			return v.fail(CodeMapPinInvalid, pinPath, fmt.Sprintf("lat=%v lon=%v", pin.Latitude, pin.Longitude))
		}
		if pin.Callout != nil {
			if err := v.validateCallout(pin.Callout, pinPath+".callout"); err != nil {
				return err
			}
		}
	}
	return nil
}

func (v *validator) validateCallout(callout *MapCallout, path string) error {
	if callout.Kind != CalloutPhoto {
		return v.fail(CodeMapCalloutInvalid, path+".kind", callout.Kind)
	}
	if callout.Asset == nil || strings.TrimSpace(callout.Asset.AssetID) == "" {
		return v.fail(CodeMapCalloutAssetUnverified, path+".asset", "")
	}
	if !hex64Pattern.MatchString(callout.Asset.SHA256) {
		return v.fail(CodeMapCalloutAssetUnverified, path+".asset.sha256", callout.Asset.SHA256)
	}
	switch callout.Connector {
	case "", ConnectorLeader, ConnectorNone:
	default:
		return v.fail(CodeCalloutConnectorUnsupported, path+".connector", callout.Connector)
	}
	switch callout.Placement {
	case "", "auto", "left", "right", "above", "below":
	default:
		return v.fail(CodeCalloutPlacementUnsupported, path+".placement", callout.Placement)
	}
	choreography := strings.TrimSpace(callout.Choreography)
	if choreography == "" {
		return v.fail(CodeMissingField, path+".choreography", "")
	}
	capability, ok := v.catalog.Lookup(choreography)
	if !ok || capability.Target != TargetMapCallout {
		return v.fail(CodeCalloutChoreographyUnknown, path+".choreography", choreography)
	}
	if callout.Evidence != nil && strings.TrimSpace(callout.Evidence.Text) == "" {
		return v.fail(CodeAttachmentEvidenceInvalid, path+".evidence.text", "")
	}
	return nil
}

func (v *validator) validateSummary(member *SummaryMember, path string) error {
	switch member.Reveal {
	case RevealProgressive, RevealReplace:
	default:
		return v.fail(CodeSummaryRevealInvalid, path+".reveal", member.Reveal)
	}
	if len(member.Points) < 2 {
		return v.fail(CodeSummaryPointsInsufficient, path+".points", fmt.Sprintf("%d", len(member.Points)))
	}
	seen := make(map[string]struct{}, len(member.Points))
	var previousEnd int64
	for index, point := range member.Points {
		pointPath := fmt.Sprintf("%s.points[%d]", path, index)
		text := strings.TrimSpace(point.Text)
		if text == "" {
			return v.fail(CodeMissingField, pointPath+".text", "")
		}
		if point.DurationUS <= 0 {
			return v.fail(CodeInvalidWindow, pointPath+".duration_us", fmt.Sprintf("%d", point.DurationUS))
		}
		if point.StartUS < v.composition.Window.StartUS || point.StartUS+point.DurationUS > v.composition.Window.EndUS() {
			return v.fail(CodeMemberOutsideWindow, pointPath, "")
		}
		key := normalizeText(text)
		if _, duplicate := seen[key]; duplicate {
			return v.fail(CodeSummaryDuplicateText, pointPath+".text", text)
		}
		seen[key] = struct{}{}
		if member.Reveal == RevealProgressive && index > 0 && point.StartUS < previousEnd {
			return v.fail(CodeSummaryOverlap, pointPath+".start_us", fmt.Sprintf("%d < %d", point.StartUS, previousEnd))
		}
		previousEnd = point.StartUS + point.DurationUS
	}
	return nil
}

func (v *validator) validateDateMember(member *DateMember, path string) error {
	if !isDateValue(member.Value) {
		return v.fail(CodeAttachmentValueInvalid, path+".value", member.Value)
	}
	if member.Position != "" && !validPosition(member.Position) {
		return v.fail(CodeAttachmentPositionInvalid, path+".position", member.Position)
	}
	if member.MotionID != "" {
		capability, ok := v.catalog.Lookup(member.MotionID)
		if !ok {
			return v.fail(CodeMotionNotInCatalog, path+".motion_id", member.MotionID)
		}
		if capability.Target != TargetDate {
			return v.fail(CodeMotionTargetMismatch, path+".motion_id", fmt.Sprintf("%s/%s", member.MotionID, capability.Target))
		}
	}
	return nil
}

func (v *validator) validateBackground() error {
	background := v.composition.Background
	if background == nil {
		return nil
	}
	switch background.Mode {
	case BackgroundIndependent:
		if background.SourceMemberID != "" || background.Snapshot != nil {
			return v.fail(CodeBackgroundSourceUnexpected, "background", background.Mode)
		}
	case BackgroundInherit:
		sourceID := strings.TrimSpace(background.SourceMemberID)
		if sourceID == "" {
			return v.fail(CodeBackgroundSourceMissing, "background.source_member_id", "")
		}
		if _, ok := v.memberIDs[sourceID]; !ok {
			return v.fail(CodeBackgroundSourceMissing, "background.source_member_id", sourceID)
		}
		if _, ok := v.persistentIDs[sourceID]; !ok {
			return v.fail(CodeBackgroundSourceNotPersist, "background.source_member_id", sourceID)
		}
		if v.memberKinds[sourceID] != KindEntity {
			return v.fail(CodeBackgroundSourceNotPersist, "background.source_member_id",
				fmt.Sprintf("%s is a %s", sourceID, v.memberKinds[sourceID]))
		}
		if background.Snapshot != nil {
			return v.fail(CodeBackgroundSourceUnexpected, "background.snapshot", background.Mode)
		}
	case BackgroundSnapshot:
		if background.SourceMemberID != "" {
			return v.fail(CodeBackgroundSourceUnexpected, "background.source_member_id", background.Mode)
		}
		if background.Snapshot == nil ||
			strings.TrimSpace(background.Snapshot.AssetID) == "" ||
			!hex64Pattern.MatchString(background.Snapshot.SHA256) {
			return v.fail(CodeSnapshotNotContentAddressed, "background.snapshot", "")
		}
	default:
		return v.fail(CodeBackgroundModeInvalid, "background.mode", background.Mode)
	}
	return nil
}

func (v *validator) validateCrossMemberRules() error {
	if v.dateAttached && v.dateMembers > 0 {
		return v.fail(CodeDuplicateDateOverlay, "members", "a date is attached and also standalone")
	}
	return nil
}

// ValidateChapterPolicy applies the chapter rules of `editorial_composition.v1`
// to a standalone policy, i.e. the producer directive before any member exists.
// It is the one chapter validator: the composition boundary and the generation
// ingress call the same function, so a payload cannot be admitted by one and
// rejected by the other.

func validPosition(position string) bool {
	switch position {
	case PositionAuto, PositionBelow, PositionAbove, PositionBadge, PositionSide:
		return true
	default:
		return false
	}
}

func isDateValue(value string) bool {
	trimmed := strings.TrimSpace(value)
	return yearPattern.MatchString(trimmed) || isoPattern.MatchString(trimmed)
}

func normalizeText(text string) string {
	return strings.Join(strings.Fields(strings.ToLower(text)), " ")
}
