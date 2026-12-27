package scriptgeneration

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

func dagBindingFixture() (*contract.GenerateResult, dagJoinBinding) {
	frozen := &contract.GenerateResult{
		AudioOutput: contract.AudioOutput{
			AudioPlan:         &capabilityaudio.CompiledAudioPlan{PlanSHA256: "plan-a"},
			CanonicalTimeline: &capabilityaudio.CanonicalTimeline{DurationUS: 12_000_000},
			FinalAudio:        &contract.FinalAudioReference{PlanSHA256: "plan-a", FinalAudioSHA256: "audio-a"},
		},
		LocalizedRenders: []contract.LocalizedRenderResult{{
			SceneID: "scene-0", Language: "en", ClipID: "clip-a", PlacementIndex: 0,
			SHA256: "render-a", CheckpointFingerprint: "fingerprint-a", RenderJobID: "job-a",
		}},
	}
	return frozen, freezeDAGJoinBinding(frozen)
}

func TestDAGJoinBindingPinsAudioPlanAndMasterDuration(t *testing.T) {
	frozen, binding := dagBindingFixture()
	require.NoError(t, binding.validateAudioSnapshot(frozen))

	changedPlan := *frozen
	plan := *frozen.AudioPlan
	plan.PlanSHA256 = "plan-b"
	changedPlan.AudioPlan = &plan
	require.ErrorIs(t, binding.validateAudioSnapshot(&changedPlan), errDAGJoinBinding)

	changedAudio := *frozen
	audio := *frozen.FinalAudio
	audio.FinalAudioSHA256 = "audio-b"
	changedAudio.FinalAudio = &audio
	require.ErrorIs(t, binding.validateAudioSnapshot(&changedAudio), errDAGJoinBinding)

	changedTimeline := *frozen
	timeline := *frozen.CanonicalTimeline
	timeline.DurationUS = 13_000_000
	changedTimeline.CanonicalTimeline = &timeline
	err := binding.validateAudioSnapshot(&changedTimeline)
	require.ErrorIs(t, err, errDAGJoinBinding)
	require.Contains(t, err.Error(), "canonical timeline")
}

func TestDAGJoinBindingAllowsNewRendersButRejectsRewrites(t *testing.T) {
	frozen, binding := dagBindingFixture()
	require.NoError(t, binding.validateRenderReceipts(frozen))

	grown := *frozen
	grown.LocalizedRenders = append([]contract.LocalizedRenderResult{}, frozen.LocalizedRenders...)
	grown.LocalizedRenders = append(grown.LocalizedRenders, contract.LocalizedRenderResult{
		SceneID: "scene-1", Language: "en", ClipID: "clip-b", SHA256: "render-b",
	})
	require.NoError(t, binding.validateRenderReceipts(&grown))

	rewritten := *frozen
	rewritten.LocalizedRenders = append([]contract.LocalizedRenderResult{}, frozen.LocalizedRenders...)
	rewritten.LocalizedRenders[0].SHA256 = "render-tampered"
	err := binding.validateRenderReceipts(&rewritten)
	require.True(t, errors.Is(err, errDAGJoinBinding))
	require.Contains(t, err.Error(), "render receipt")
}

func TestDAGJoinBindingFingerprintCompletionScenarios(t *testing.T) {
	result := func(sha, fingerprint, renderJob string) *contract.GenerateResult {
		return &contract.GenerateResult{LocalizedRenders: []contract.LocalizedRenderResult{{
			SceneID: "scene-intro", Language: "it", ClipID: "yt_OykoWBpNl8Y_122_136_v1", PlacementIndex: 2,
			SHA256: sha, CheckpointFingerprint: fingerprint, RenderJobID: renderJob,
		}}}
	}
	cases := []struct {
		name       string
		frozen     *contract.GenerateResult
		live       *contract.GenerateResult
		wantReject bool
	}{
		{
			name:   "identical receipt",
			frozen: result("sha-a", "fp-a", "job-a"),
			live:   result("sha-a", "fp-a", "job-a"),
		},
		{
			name:   "fingerprint completed before freeze",
			frozen: result("sha-a", "fp-a", "job-a"),
			live:   result("sha-a", "fp-a", "job-a"),
		},
		{
			// JF-02: SHA256 and RenderJobID are byte-identical; only the
			// checkpoint metadata arrives after the fan-out froze.
			name:   "resume from checkpoint completes the fingerprint after freeze",
			frozen: result("sha-a", "", "job-a"),
			live:   result("sha-a", "fp-a", "job-a"),
		},
		{
			name:       "certified content changed",
			frozen:     result("sha-a", "", "job-a"),
			live:       result("sha-b", "fp-a", "job-a"),
			wantReject: true,
		},
		{
			name:       "already certified fingerprint changed",
			frozen:     result("sha-a", "fp-a", "job-a"),
			live:       result("sha-a", "fp-b", "job-a"),
			wantReject: true,
		},
		{
			name:       "render identity replaced",
			frozen:     result("sha-a", "", "job-a"),
			live:       result("sha-a", "fp-a", "job-b"),
			wantReject: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			binding := freezeDAGJoinBinding(tc.frozen)
			err := binding.validateRenderReceipts(tc.live)
			if tc.wantReject {
				require.ErrorIs(t, err, errDAGJoinBinding)
				return
			}
			require.NoError(t, err)
		})
	}

	// A legitimate late completion must not become a permanent exemption:
	// once adopted, a different fingerprint is still a frozen-plan violation.
	binding := freezeDAGJoinBinding(result("sha-a", "", "job-a"))
	require.NoError(t, binding.validateRenderReceipts(result("sha-a", "fp-a", "job-a")))
	require.ErrorIs(t, binding.validateRenderReceipts(result("sha-a", "fp-b", "job-a")), errDAGJoinBinding)
}

func TestDAGJoinBindingIgnoresEmptyPlanIdentity(t *testing.T) {
	// Legacy runs without a compiled plan keep the pre-certification behaviour:
	// an empty frozen identity cannot reject an empty compiled snapshot.
	binding := freezeDAGJoinBinding(&contract.GenerateResult{})
	require.NoError(t, binding.validateAudioSnapshot(&contract.GenerateResult{}))
	require.NoError(t, binding.validateRenderReceipts(&contract.GenerateResult{}))
}

// SL-13: the frozen projection must be a value-owned map and a stable hash,
// so a late render receipt cannot mutate the comparison basis.
func TestDAGJoinBindingFreezeOwnsReceiptMap(t *testing.T) {
	result := &contract.GenerateResult{
		LocalizedRenders: []contract.LocalizedRenderResult{{SceneID: "c01", Language: "it", ClipID: "k1"}},
	}
	frozen := freezeDAGJoinBinding(result)
	want := frozen.projectionHash
	result.LocalizedRenders[0].SceneID = "c02"
	if frozen.projectionHash != want {
		t.Fatalf("frozen projection mutated: %s -> %s", want, frozen.projectionHash)
	}
	if len(frozen.renderReceipts) != 1 {
		t.Fatalf("frozen receipts = %d, want 1", len(frozen.renderReceipts))
	}
}

// SL-13: a slice reused across the freeze/join boundary must not be able to
// drift in place while the SHA fields still match.
func TestDAGJoinBindingDetectsInPlacePlanSliceMutation(t *testing.T) {
	frozen, _ := dagBindingFixture()
	frozen.AudioPlan.Events = []capabilityaudio.AudioEvent{{EventID: "e0", TimelineStartUS: 1, DurationUS: 2}}
	rebinding := freezeDAGJoinBinding(frozen)
	require.NoError(t, rebinding.validateAudioSnapshot(frozen))

	frozen.AudioPlan.Events[0].DurationUS = 99
	require.ErrorIs(t, rebinding.validateAudioSnapshot(frozen), errDAGJoinBinding)
}

func TestDAGJoinBindingRestoresOnlyProvenRenderJobID(t *testing.T) {
	proven := contract.LocalizedRenderResult{
		SceneID: "scene-intro", Language: "en", ClipID: "clip-c01", PlacementIndex: 1,
		SHA256: "sha-proven", CheckpointFingerprint: "", RenderJobID: "job-original",
		RenderJobIDEvidence: "evidence-1", DriveFileID: "drive-1",
	}
	provenFrozen := &contract.GenerateResult{LocalizedRenders: []contract.LocalizedRenderResult{proven}}
	binding := freezeDAGJoinBinding(provenFrozen)

	live := *provenFrozen
	live.LocalizedRenders = []contract.LocalizedRenderResult{proven}
	live.LocalizedRenders[0].CheckpointFingerprint = "fp-1"
	live.LocalizedRenders[0].RenderJobID = ""
	require.NoError(t, binding.validateRenderReceipts(&live))
	require.Equal(t, "job-original", live.LocalizedRenders[0].RenderJobID)

	noEvidence := *provenFrozen
	noEvidence.LocalizedRenders = []contract.LocalizedRenderResult{proven}
	noEvidence.LocalizedRenders[0].RenderJobIDEvidence = ""
	noEvidence.LocalizedRenders[0].DriveFileID = ""
	noEvidenceBinding := freezeDAGJoinBinding(&noEvidence)
	unproven := *provenFrozen
	unproven.LocalizedRenders = []contract.LocalizedRenderResult{proven}
	unproven.LocalizedRenders[0].CheckpointFingerprint = "fp-1"
	unproven.LocalizedRenders[0].RenderJobID = ""
	unproven.LocalizedRenders[0].RenderJobIDEvidence = ""
	unproven.LocalizedRenders[0].DriveFileID = ""
	require.ErrorIs(t, noEvidenceBinding.validateRenderReceipts(&unproven), errDAGJoinBinding)

	twoJobs := *provenFrozen
	twoJobs.LocalizedRenders = []contract.LocalizedRenderResult{proven}
	twoJobs.LocalizedRenders[0].CheckpointFingerprint = "fp-1"
	twoJobs.LocalizedRenders[0].RenderJobID = "job-different"
	require.ErrorIs(t, binding.validateRenderReceipts(&twoJobs), errDAGJoinBinding)
}
