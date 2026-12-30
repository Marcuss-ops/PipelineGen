// Package script — sfx_vocabulary.go is the ONE definition of the sound
// effect vocabulary the payload addresses: the overlay groups a cue can be
// bound to, and the indexed families a random policy can draw from.
//
// Each vocabulary used to exist as literal lists in two places (the overlay
// projection vs the payload validation, and the family pools vs the payload
// validation). A member added to one side was silently dropped by the other,
// so both vocabularies live here and every side reads them.

package script

import "strings"

// SFXGroup is one addressable group in audio.overlay_group_sfx.
type SFXGroup string

const (
	// SFXGroupDefault is the run-level fallback policy, never an item family.
	SFXGroupDefault SFXGroup = "default"
	// SFXGroupImages addresses single and composite image items.
	SFXGroupImages SFXGroup = "images"
	// SFXGroupPhrases addresses phrase and phrase-chain cards.
	SFXGroupPhrases SFXGroup = "phrases"
	// SFXGroupDates addresses date cards.
	SFXGroupDates SFXGroup = "dates"
	// SFXGroupNumbers addresses metric/number cards.
	SFXGroupNumbers SFXGroup = "numbers"
	// SFXGroupMaps addresses map items.
	SFXGroupMaps SFXGroup = "maps"
	// SFXGroupEntities addresses entity cards.
	SFXGroupEntities SFXGroup = "entities"
	// SFXGroupCharts addresses chart cards.
	SFXGroupCharts SFXGroup = "charts"
	// SFXGroupClips addresses clip-card cues (a payload selector only).
	SFXGroupClips SFXGroup = "clips"
)

// sfxGroupOrder is the accepted vocabulary in its documented order. The set
// and the payload error message are both derived from it, so neither can
// drift from the groups the projection emits.
var sfxGroupOrder = []SFXGroup{
	SFXGroupDefault, SFXGroupImages, SFXGroupPhrases, SFXGroupDates,
	SFXGroupNumbers, SFXGroupMaps, SFXGroupEntities, SFXGroupCharts,
	SFXGroupClips,
}

var sfxGroupSet = func() map[SFXGroup]struct{} {
	set := make(map[SFXGroup]struct{}, len(sfxGroupOrder))
	for _, group := range sfxGroupOrder {
		set[group] = struct{}{}
	}
	return set
}()

// SFXGroupNames lists the accepted groups in their documented order.
func SFXGroupNames() []string {
	names := make([]string, 0, len(sfxGroupOrder))
	for _, group := range sfxGroupOrder {
		names = append(names, string(group))
	}
	return names
}

// IsKnownSFXGroup reports whether the payload may address the group. Matching
// is exact on purpose: the projection looks the key up verbatim, so a
// case-folded acceptance would only turn a rejected key into a silent no-op.
func IsKnownSFXGroup(group string) bool {
	_, ok := sfxGroupSet[SFXGroup(group)]
	return ok
}

// SFXGroupList is the accepted vocabulary as one comma-separated string, the
// form the payload error reports.
func SFXGroupList() string {
	return strings.Join(SFXGroupNames(), ", ")
}

// SFXFamily is one indexed sound-effect family. A family names the pool a
// random policy draws from; it is not an overlay group.
type SFXFamily string

const (
	// SFXFamilyWhoosh is the air-cut vocabulary (the built-in whoosh family).
	SFXFamilyWhoosh SFXFamily = "whoosh"
	// SFXFamilyTransition is the cut/join vocabulary.
	SFXFamilyTransition SFXFamily = "transition"
	// SFXFamilyImpact is the hit/slam vocabulary.
	SFXFamilyImpact SFXFamily = "impact"
	// SFXFamilyRiser is the build/tension vocabulary.
	SFXFamilyRiser SFXFamily = "riser"
	// SFXFamilyFoley is real-world diegetic action sound.
	SFXFamilyFoley SFXFamily = "foley"
	// SFXFamilyPhoto is the photographic/still-image vocabulary.
	SFXFamilyPhoto SFXFamily = "photo"
	// SFXFamilyUI is interface/whoosh vocabulary.
	SFXFamilyUI SFXFamily = "ui"
	// SFXFamilyTyping is the short key/carriage vocabulary used by the
	// typewriter reveal lane (R61-09). It is a distinct family so an explicit
	// typing policy can never fall back to a generic whoosh.
	SFXFamilyTyping SFXFamily = "typing"
)

// sfxFamilyOrder is the accepted family vocabulary in its documented order:
// the payload error message and the per-family pools are both derived from
// it, so neither can list a family the other does not. It matches the
// editorial families the indexed pool admits (sound_effect_pool.go), so a
// family the catalog carries is never rejected at ingress.
var sfxFamilyOrder = []SFXFamily{
	SFXFamilyWhoosh, SFXFamilyTransition, SFXFamilyImpact, SFXFamilyRiser,
	SFXFamilyFoley, SFXFamilyPhoto, SFXFamilyUI, SFXFamilyTyping,
}

// SFXFamilyNames lists the accepted families in their documented order.
func SFXFamilyNames() []string {
	names := make([]string, 0, len(sfxFamilyOrder))
	for _, family := range sfxFamilyOrder {
		names = append(names, string(family))
	}
	return names
}

// IsKnownSFXFamily reports whether a random policy may draw from the family.
// The caller already lowercases and trims payload input, matching the indexed
// family tags.
func IsKnownSFXFamily(family string) bool {
	for _, known := range sfxFamilyOrder {
		if string(known) == family {
			return true
		}
	}
	return false
}

// SFXFamilyList is the accepted family vocabulary in its prose form, the
// form the payload error reports.
func SFXFamilyList() string {
	names := SFXFamilyNames()
	if len(names) <= 1 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + ", or " + names[len(names)-1]
}
