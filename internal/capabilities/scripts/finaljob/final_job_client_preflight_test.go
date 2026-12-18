package finaljob

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// The Producer's preflight gate must refuse a deterministic Master 422 before
// a GPU render or a remote handoff is submitted (ticket #140). These tests
// exercise the exact gate called by finalJobFinalizeEnvelope, not a copy of
// the validator.
func TestClientPreflightGateAcceptsCanonicalPlan(t *testing.T) {
	plan, assets := dryRunFixture(t)
	raw, err := json.Marshal(plan)
	require.NoError(t, err)
	require.NoError(t, enforceFinalJobV2DryRun(string(raw), assets))
}

func TestClientPreflightGateRefusesUnsupportedMasterCapability(t *testing.T) {
	plan, assets := dryRunFixture(t)
	raw, err := json.Marshal(plan)
	require.NoError(t, err)

	original := finalJobMasterCapabilities
	t.Cleanup(func() { finalJobMasterCapabilities = original })
	limited := original
	limited.VideoCodecs = []string{"hevc"}
	finalJobMasterCapabilities = limited

	err = enforceFinalJobV2DryRun(string(raw), assets)
	require.Error(t, err)
	require.Contains(t, err.Error(), DryRunCodeCapability)
	require.Contains(t, err.Error(), "before submit")
}

func TestClientPreflightGateRefusesUnknownField(t *testing.T) {
	plan, assets := dryRunFixture(t)
	raw, err := json.Marshal(plan)
	require.NoError(t, err)
	withUnknown := string(raw[:len(raw)-1]) + `,"future_field":1}`

	err = enforceFinalJobV2DryRun(withUnknown, assets)
	require.Error(t, err)
	require.Contains(t, err.Error(), DryRunCodeUnknownField)
	require.Contains(t, err.Error(), "before submit")
}
