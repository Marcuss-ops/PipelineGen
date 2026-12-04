package scriptgeneration

import (
	"testing"

	audiocap "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaregistry"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func bgmPolicyRequest(mix audiocap.AudioMixPolicy) GenerateRequest {
	req := GenerateRequest{Project: "gratteri-de-gennaro", ChannelID: "default", IdempotencyKey: "bgm-policy-test"}
	req.Audio = audiocap.AudioModeCombinedTimeline
	req.MixPolicy = mix
	return req
}

// TestApplyEditingAssetPolicyKeepsVoiceoverOnlySingleLayer pins Ticket 08A's
// root cause: mix_policy=voiceover_only is a ONE-layer deliverable, so the
// implicit BGM selection must not add a track the mix then discards (52.5s of
// decode/mix/re-encode on de-r8-final).
func TestApplyEditingAssetPolicyKeepsVoiceoverOnlySingleLayer(t *testing.T) {
	req := bgmPolicyRequest(audiocap.MixVoiceoverOnly)
	if err := ApplyEditingAssetPolicy(&req, mediaregistry.DefaultEditingAssetsPolicy()); err != nil {
		t.Fatalf("apply editing asset policy: %v", err)
	}
	if len(req.BackgroundMusic) != 0 {
		t.Fatalf("background_music=%+v, want none for voiceover_only", req.BackgroundMusic)
	}
}

// TestApplyEditingAssetPolicyStillInjectsBGMForDuckedMix pins that the fix is
// scoped: the ducked-clip mix keeps the policy-selected bed.
func TestApplyEditingAssetPolicyStillInjectsBGMForDuckedMix(t *testing.T) {
	req := bgmPolicyRequest(audiocap.MixVoiceoverWithDuckedClip)
	if err := ApplyEditingAssetPolicy(&req, mediaregistry.DefaultEditingAssetsPolicy()); err != nil {
		t.Fatalf("apply editing asset policy: %v", err)
	}
	if len(req.BackgroundMusic) != 1 {
		t.Fatalf("background_music=%+v, want the policy-selected BGM", req.BackgroundMusic)
	}
}

// TestApplyEditingAssetPolicyKeepsExplicitBGMonVoiceoverOnly pins the other
// half of the rule: an explicit bed is caller intent and survives the policy.
func TestApplyEditingAssetPolicyKeepsExplicitBGMonVoiceoverOnly(t *testing.T) {
	req := bgmPolicyRequest(audiocap.MixVoiceoverOnly)
	req.BackgroundMusic = []scriptpkg.BackgroundMusicIntent{{AssetID: "bgm-explicit"}}
	if err := ApplyEditingAssetPolicy(&req, mediaregistry.DefaultEditingAssetsPolicy()); err != nil {
		t.Fatalf("apply editing asset policy: %v", err)
	}
	if len(req.BackgroundMusic) != 1 || req.BackgroundMusic[0].AssetID != "bgm-explicit" {
		t.Fatalf("background_music=%+v, want the explicit bed preserved", req.BackgroundMusic)
	}
}
