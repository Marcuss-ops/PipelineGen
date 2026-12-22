// Package renderdedupe owns the canonical identity of a RENDER, as opposed
// to the identity of a placement. It is the local, testable core of VS-02 and
// VS-03: the editorial plan may mention one clip 185 times, but the GPU only
// needs one artifact per distinct visual variant.
//
// Nothing here is editorial policy: Compile preserves the caller's order and
// fans the certified artifact back to every placement. A false hit is much
// worse than an extra render, so every field that can change burned pixels
// belongs to the key and an incomplete key is never deduplicated.
package renderdedupe

import (
	"strconv"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// VariantKey is the content identity of one rendered artifact. It deliberately
// excludes RunID, SceneID, PlacementID and queue/receipt identity: those
// certify a USE of the artifact, not its bytes (VS-01).
type VariantKey struct {
	SourceSHA256    string `json:"source_sha256"`
	ASSSHA256       string `json:"ass_sha256"`
	Language        string `json:"language"`
	SourceInMS      int64  `json:"source_in_ms"`
	SourceOutMS     int64  `json:"source_out_ms"`
	ProfileSHA256   string `json:"profile_sha256"`
	RendererVersion string `json:"renderer_version"`
	OverlaySHA256   string `json:"overlay_sha256,omitempty"`
	RequiredAvcC    string `json:"required_avcc,omitempty"`
	Scope           string `json:"scope,omitempty"` // publication lane: ObjectStore, Drive, video_only
}

// Complete reports whether the key contains the minimum render-relevant
// facts. A burn-in render without an ASS digest is never deduplicated.
func (v VariantKey) Complete() bool {
	return v.SourceSHA256 != "" && v.Language != "" && v.ProfileSHA256 != "" && v.RendererVersion != "" && v.SourceOutMS >= v.SourceInMS
}

// String is the stable identity used by the plan compiler, the in-flight
// registry and the persistent cache lookup. NUL separators are avoided by
// marshalling a typed struct: adjacent fields cannot collide.
func (v VariantKey) String() string {
	hash, err := digest.CanonicalJSONSHA256(v)
	if err != nil {
		return ""
	}
	return hash
}

// Request is one placement asking for a rendered artifact.
type Request struct {
	Key         VariantKey
	PlacementID string
	SceneID     string
	Index       int
	// BurnIn is true when the placement burns language-specific subtitles.
	// An empty ASS digest with BurnIn is a hard error: it cannot share.
	BurnIn bool
}

// Group is one GPU render serving one or more placements.
type Group struct {
	Key        VariantKey
	Hash       string
	Placements []Request
	// InMS/OutMS are the widest certified window among the members: a
	// shorter member can be served by a superset of frames.
	InMS  int64
	OutMS int64
}

// Stats is the telemetry payload of VS-06.
type Stats struct {
	Placements     int `json:"placements"`
	RenderRequests int `json:"render_requests"`
	UniqueVariants int `json:"unique_variants"`
	DedupSavings   int `json:"dedup_savings"`
	IncompleteKeys int `json:"incomplete_keys"`
}

// Compiled is the deterministic render plan: groups are in first-seen order
// and placements keep their original order inside each group.
type Compiled struct {
	Groups []Group
	Stats  Stats
}

// Compile collapses equivalent placements without changing editorial order.
// Two windows are shared only when one includes the other; partially
// overlapping windows stay distinct because the extra frames are not
// guaranteed to be present in the cached artifact.
func Compile(requests []Request) Compiled {
	out := Compiled{Groups: make([]Group, 0, len(requests))}
	byKey := make(map[string]int, len(requests))
	out.Stats.Placements = len(requests)
	for _, req := range requests {
		// Group on the visual identity WITHOUT the requested window: the
		// coalescer reconciles windows by inclusion below. Including the window
		// in the grouping hash would make every placement look unique.
		groupIdentity := req.Key
		groupIdentity.SourceInMS, groupIdentity.SourceOutMS = 0, 0
		hash := groupIdentity.String()
		if hash == "" || !req.Key.Complete() || (req.BurnIn && req.Key.ASSSHA256 == "") {
			out.Stats.IncompleteKeys++
			// An unsafe key gets its own group: never guess an identity.
			hash = hash + ":incomplete:" + req.PlacementID
		}
		idx, ok := byKey[hash]
		if !ok {
			out.Groups = append(out.Groups, Group{
				Key: req.Key, Hash: hash, Placements: []Request{req},
				InMS: req.Key.SourceInMS, OutMS: req.Key.SourceOutMS,
			})
			byKey[hash] = len(out.Groups) - 1
			continue
		}
		g := &out.Groups[idx]
		if !windowCovers(g.InMS, g.OutMS, req.Key.SourceInMS, req.Key.SourceOutMS) &&
			!windowCovers(req.Key.SourceInMS, req.Key.SourceOutMS, g.InMS, g.OutMS) {
			// Partial overlap: keep a separate group under the same base key.
			splitHash := hash + ":window:" + strconv.FormatInt(req.Key.SourceInMS, 10) + ":" + strconv.FormatInt(req.Key.SourceOutMS, 10)
			sidx, split := byKey[splitHash]
			if !split {
				out.Groups = append(out.Groups, Group{Key: req.Key, Hash: splitHash, Placements: []Request{req},
					InMS: req.Key.SourceInMS, OutMS: req.Key.SourceOutMS})
				byKey[splitHash] = len(out.Groups) - 1
				continue
			}
			g = &out.Groups[sidx]
		}
		g.Placements = append(g.Placements, req)
		if req.Key.SourceInMS < g.InMS {
			g.InMS = req.Key.SourceInMS
		}
		if req.Key.SourceOutMS > g.OutMS {
			g.OutMS = req.Key.SourceOutMS
		}
	}
	out.Stats.RenderRequests = len(requests)
	out.Stats.UniqueVariants = len(out.Groups)
	out.Stats.DedupSavings = out.Stats.RenderRequests - out.Stats.UniqueVariants
	return out
}

func windowCovers(aIn, aOut, bIn, bOut int64) bool {
	return aIn <= bIn && aOut >= bOut
}
