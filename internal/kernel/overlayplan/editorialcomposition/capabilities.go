package editorialcomposition

// Catalog is the declared capability surface of the motion registry. Chain and
// hold participation is read from here; the compiler never classifies a motion
// by an id prefix.
type Catalog struct {
	SchemaVersion   string             `json:"schema_version"`
	CatalogRevision string             `json:"catalog_revision,omitempty"`
	Description     string             `json:"description,omitempty"`
	Motions         []MotionCapability `json:"motions"`

	byID map[string]MotionCapability
}

// MotionCapability is one motion's declared participation.
type MotionCapability struct {
	MotionID               string `json:"motion_id"`
	Family                 string `json:"family,omitempty"`
	Target                 string `json:"target"`
	SupportsChain          bool   `json:"supports_chain"`
	SupportsSharedCanvas   bool   `json:"supports_shared_canvas"`
	SupportsPersistentHold bool   `json:"supports_persistent_hold"`
	MaxHoldUS              int64  `json:"max_hold_us,omitempty"`
}

// Motion targets.
const (
	TargetPhrase     = "phrase"
	TargetImage      = "image"
	TargetDate       = "date"
	TargetMetric     = "metric"
	TargetCaption    = "caption"
	TargetMap        = "map"
	TargetMapCallout = "map_callout"
	TargetChart      = "chart"
)

// ParseCatalog strictly parses a capability catalog. Duplicate ids and an
// unexpected schema version are errors: a catalog that cannot be trusted must
// not be used to admit a composition.
