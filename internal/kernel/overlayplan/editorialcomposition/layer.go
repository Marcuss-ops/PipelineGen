package editorialcomposition

// Layer roles. They are semantic: RenderingGen owns the geometry behind each
// role, this contract only fixes the role and the timing relationship.
const (
	LayerBackground = "background"
	LayerImage      = "image"
	LayerPhrase     = "phrase"
	LayerChart      = "chart"
	LayerMap        = "map"
	LayerMapCallout = "map_callout"
	LayerSummary    = "summary"
	LayerChapter    = "chapter"
	LayerDate       = "date"
	LayerMetric     = "metric"
	LayerCaption    = "caption"
)

// Layer z-order bands. They are declared so two boundaries cannot disagree on
// what sits above what: background < media < editorial < chapter.
const (
	ZBackground = -100
	ZMedia      = 0
	ZEditorial  = 10
	ZChapter    = 40
)

// Layers is the lowered document a renderer consumes. It is a pure projection:
// the same composition always lowers to the same bytes.
type Layers struct {
	SchemaVersion string      `json:"schema_version"`
	CompositionID string      `json:"composition_id"`
	SceneID       string      `json:"scene_id"`
	Window        Window      `json:"window"`
	Background    *Background `json:"background,omitempty"`
	Layers        []Layer     `json:"layers"`
}

// Layer is one ordered layer intent.
type Layer struct {
	LayerID    string `json:"layer_id"`
	MemberID   string `json:"member_id,omitempty"`
	Role       string `json:"role"`
	StartUS    int64  `json:"start_us"`
	DurationUS int64  `json:"duration_us"`
	Z          int    `json:"z"`
	MotionID   string `json:"motion_id,omitempty"`
	LinkGroup  string `json:"link_group,omitempty"`
	LinkOrder  int    `json:"link_order,omitempty"`
	Hold       string `json:"hold,omitempty"`
	Persistent bool   `json:"persistent,omitempty"`
	// ParentLayerID is set for an attachment: it names the layer the value
	// belongs to, so a date is never a competing sibling.
	ParentLayerID string `json:"parent_layer_id,omitempty"`
	// AnchorPinID is set for a map callout: the leader line ends on this pin.
	AnchorPinID string         `json:"anchor_pin_id,omitempty"`
	Asset       *AssetRef      `json:"asset,omitempty"`
	Text        string         `json:"text,omitempty"`
	Lane        string         `json:"lane,omitempty"`
	Position    string         `json:"position,omitempty"`
	DateValue   string         `json:"date_value,omitempty"`
	Chapter     *Chapter       `json:"chapter,omitempty"`
	Chart       *ChartMember   `json:"chart,omitempty"`
	Map         *MapMember     `json:"map,omitempty"`
	Summary     *SummaryMember `json:"summary,omitempty"`
}

// Lower validates the composition and projects it onto ordered layer intents.
// A composition that does not validate never lowers.
