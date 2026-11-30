package overlays

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestWriteMapDecisionReportForPlanScopesTheFileByPlan is the durability rule:
// every run reuses item ids, so the durable directory must nest under the plan
// id or two jobs would overwrite the same trail.
func TestWriteMapDecisionReportForPlanScopesTheFileByPlan(t *testing.T) {
	dir := t.TempDir()
	report := NewMapDecisionReport("run_abc", "static__milano__map__01", "seed")
	report.AddExclusion(MapExclusionOutsideWindow, "Milano spoken at 0.291 s")

	path, err := WriteMapDecisionReportForPlan(dir, report)
	require.NoError(t, err)
	require.Equal(t, filepath.Join(dir, "run_abc", "static__milano__map__01.map-decision.json"), path)
	require.FileExists(t, path)

	// A report without a plan id keeps the flat layout instead of writing a
	// directory named after nothing.
	flat, err := WriteMapDecisionReportForPlan(dir, &MapDecisionReport{ItemID: "map-1"})
	require.NoError(t, err)
	require.Equal(t, filepath.Join(dir, "map-1.map-decision.json"), flat)
}

func TestParseMapPlaceExclusionsDecodesTheWireForm(t *testing.T) {
	// The annotation crosses the plan freeze and the wire as generic JSON.
	params := map[string]any{MapPlaceExclusionsParam: map[string]any{
		"start_us": float64(3520000), "end_us": float64(8952000),
		"places": []any{
			map[string]any{"entity_id": "ent_milano", "label": "Milano", "start_us": float64(291125), "end_us": float64(947375)},
			map[string]any{"label": "solo-label"},
			map[string]any{"entity_id": "  ", "label": "  "},
		},
	}}
	window, ok := ParseMapPlaceExclusions(params)
	require.True(t, ok)
	require.Equal(t, int64(3_520_000), window.StartUS)
	require.Len(t, window.Places, 2, "a completely empty entry is dropped")
	require.Equal(t, int64(291125), window.Places[0].StartUS)
	require.Equal(t, "solo-label", window.Places[1].Label)
	_, ok = ParseMapPlaceExclusions(nil)
	require.False(t, ok)
	_, ok = ParseMapPlaceExclusions(map[string]any{MapPlaceExclusionsParam: "not-a-list"})
	require.False(t, ok)
}
