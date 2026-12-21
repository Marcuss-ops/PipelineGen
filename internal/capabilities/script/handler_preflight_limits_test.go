package script

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/usecase/gencore"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	"github.com/stretchr/testify/require"
)

func TestCollectEffectiveGeneratorLimitsUsesValidatorConfiguration(t *testing.T) {
	cfg := config.ScriptsConfig{MaxSegmentsCap: 100, MaxSegmentRegenerationAttempts: 4}
	env := &scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{{
		ID: "episode-it-en", Language: "it", Output: scriptpkg.OutputSpec{Languages: []string{"it", "en", "it"}},
		Source: scriptpkg.SourceSpec{ClipIDs: []string{"intro-clip"}},
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{{
			ID: "scene-1", ClipIDs: []string{"clip-a", "clip-b"},
		}}},
	}}}

	limits := collectEffectiveGeneratorLimits(env, gencore.NewPayloadValidator(cfg))
	require.Equal(t, 100, limits.MaxSegmentsPerItem)
	require.Equal(t, 4, limits.MaxSegmentRegenerationAttempts)
	require.Equal(t, 5, limits.MaxSegmentGenerationCalls)
	require.Equal(t, 3, limits.MaxRunExecutions)
	require.Equal(t, 1, len(limits.Items))
	require.Equal(t, []string{"it", "en"}, limits.Items[0].Languages)
	require.Equal(t, 1, limits.Items[0].DeclaredSegments)
	require.Equal(t, 99, limits.Items[0].SegmentsRemaining)
	require.Equal(t, 3, limits.Items[0].DeclaredClipPlacements)
	require.Equal(t, 6, limits.Items[0].DeclaredLocalizedClipRenders)
	require.Equal(t, 12, limits.MinimumNarrationWords)
	require.Equal(t, 900, limits.LongformEpilogueMinWords)
	require.Equal(t, 1350, limits.LongformEpilogueMaxWords)
	require.Equal(t, int64(250), limits.ClipDurationToleranceMS)
}

func TestCollectEffectiveGeneratorLimitsReportsDisabledCap(t *testing.T) {
	limits := collectEffectiveGeneratorLimits(&scriptpkg.GenerationEnvelopeV2{},
		gencore.NewPayloadValidator(config.ScriptsConfig{MaxSegmentsCap: -1}))
	require.True(t, limits.SegmentCapDisabled)
	require.Equal(t, -1, limits.MaxSegmentsPerItem)
}
