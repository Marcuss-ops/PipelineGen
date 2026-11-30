package overlayplan

import (
	"strings"
	"testing"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/stretchr/testify/require"
)

// requireCase keeps the gate table small: a plan (kinds only), a presentation
// and the expectation.
func requirePlan(items ...capmodel.OverlayItem) *capmodel.OverlayPlan {
	return &capmodel.OverlayPlan{Items: items}
}

func requirePresentation(require []string, enabled bool) *scriptpkg.MapPresentation {
	return &scriptpkg.MapPresentation{Enabled: enabled, Require: require}
}

func TestApplyRequestedMapPresentationFailsClosedWithoutMapItem(t *testing.T) {
	phrase := capmodel.OverlayItem{ID: "phrase-1", Kind: "phrase"}
	err := ApplyRequestedMapPresentation(requirePlan(phrase), requirePresentation([]string{"pins", "pin_timing"}, true))
	require.ErrorIs(t, err, ErrMapRequirementUnsatisfied)
	require.Contains(t, err.Error(), "pins")
	require.Contains(t, err.Error(), "phrase=1", "the error must name what was planned instead")
	require.Contains(t, err.Error(), "grounded no resolvable place")
}

func TestApplyRequestedMapPresentationFailsOnEmptyPlan(t *testing.T) {
	err := ApplyRequestedMapPresentation(requirePlan(), requirePresentation([]string{"pins"}, true))
	require.ErrorIs(t, err, ErrMapRequirementUnsatisfied)
	require.Contains(t, err.Error(), "overlays: none")
}

// A requirement with maps explicitly disabled is a contradiction, not an
// implicit waiver: the payload must be fixed, not the promise ignored.
func TestApplyRequestedMapPresentationFailsWhenDisabledWithRequirement(t *testing.T) {
	err := ApplyRequestedMapPresentation(requirePlan(), requirePresentation([]string{"pins"}, false))
	require.ErrorIs(t, err, ErrMapRequirementUnsatisfied)
	require.Contains(t, err.Error(), "enabled=false contradicts the requirement")
}

// Without a requirement there is no promise to break: a map-less plan stays a
// legitimate outcome (the report declares it).
func TestApplyRequestedMapPresentationAllowsNoMapWithoutRequirement(t *testing.T) {
	require.NoError(t, ApplyRequestedMapPresentation(requirePlan(capmodel.OverlayItem{ID: "phrase-1", Kind: "phrase"}), requirePresentation(nil, true)))
}

func TestApplyRequestedMapPresentationCarriesRequirementToTheItem(t *testing.T) {
	plan := requirePlan(capmodel.OverlayItem{ID: "map-1", Kind: "map", Map: &capmodel.MapOverlay{}})
	require.NoError(t, ApplyRequestedMapPresentation(plan, requirePresentation([]string{"pins", "pin_presentation"}, true)))
	require.Equal(t, []string{"pins", "pin_presentation"}, plan.Items[0].Params["map_require"])
}

// A map item without a grounded declaration cannot satisfy pins either: the
// materializer rejects it before this gate, and the gate must not paper over
// a nil Map by counting the item as a renderable map.
func TestRequireMapItemIgnoresUndeclaredMapItems(t *testing.T) {
	err := requireMapItem(requirePlan(capmodel.OverlayItem{ID: "map-1", Kind: "map"}), scriptpkg.MapPresentation{
		Enabled: true,
		Require: []string{"pins"},
	})
	require.ErrorIs(t, err, ErrMapRequirementUnsatisfied)
	require.True(t, strings.Contains(err.Error(), "map=1"))
}
