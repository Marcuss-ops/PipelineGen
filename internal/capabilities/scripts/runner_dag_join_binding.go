package scriptgeneration

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

// errDAGJoinBinding classifies a frozen-plan violation at the audio/render
// join (ticket #146). A join across two different plan revisions would mux
// audio compiled for revision N with render bytes from revision N-1; that is
// never a recoverable partial result, so the run fails closed instead.
var errDAGJoinBinding = errors.New("audio/render DAG join: frozen plan changed")

// dagJoinBinding is the identity captured when the render fan-out is deferred
// and the audio compile starts on its isolated snapshot. It covers the audio
// plan digest, the canonical sample-domain master duration and the receipts of
// the render variants already certified at freeze time.
type dagJoinBinding struct {
	audioPlanSHA       string
	finalAudioSHA      string
	timelineDurationUS int64
	renderReceipts     map[string]string
}

// freezeDAGJoinBinding snapshots the plan identity before the two branches
// diverge. Callers hold localizedRenderMu when render callbacks can still run.
func freezeDAGJoinBinding(result *contract.GenerateResult) dagJoinBinding {
	binding := dagJoinBinding{renderReceipts: make(map[string]string)}
	if result == nil {
		return binding
	}
	if result.AudioPlan != nil {
		binding.audioPlanSHA = strings.TrimSpace(result.AudioPlan.PlanSHA256)
	}
	if result.FinalAudio != nil {
		binding.finalAudioSHA = strings.TrimSpace(result.FinalAudio.FinalAudioSHA256)
	}
	if result.CanonicalTimeline != nil {
		binding.timelineDurationUS = result.CanonicalTimeline.DurationUS
	}
	for _, rendered := range result.LocalizedRenders {
		binding.renderReceipts[localizedRenderReceiptKey(rendered)] = localizedRenderReceiptValue(rendered)
	}
	return binding
}

// validateAudioSnapshot rejects an audio branch that changed the compiled
// plan, the certified final-audio bytes or the canonical timeline duration
// while the render branch was running.
func (b dagJoinBinding) validateAudioSnapshot(snapshot *contract.GenerateResult) error {
	if snapshot == nil {
		return fmt.Errorf("%w: nil audio snapshot", errDAGJoinBinding)
	}
	planSHA := ""
	if snapshot.AudioPlan != nil {
		planSHA = strings.TrimSpace(snapshot.AudioPlan.PlanSHA256)
	}
	if b.audioPlanSHA != "" && planSHA != b.audioPlanSHA {
		return fmt.Errorf("%w: audio plan %q at freeze, %q at join", errDAGJoinBinding, b.audioPlanSHA, planSHA)
	}
	finalSHA := ""
	if snapshot.FinalAudio != nil {
		finalSHA = strings.TrimSpace(snapshot.FinalAudio.FinalAudioSHA256)
	}
	if b.finalAudioSHA != "" && finalSHA != b.finalAudioSHA {
		return fmt.Errorf("%w: final audio %q at freeze, %q at join", errDAGJoinBinding, b.finalAudioSHA, finalSHA)
	}
	var durationUS int64
	if snapshot.CanonicalTimeline != nil {
		durationUS = snapshot.CanonicalTimeline.DurationUS
	}
	if b.timelineDurationUS != 0 && durationUS != b.timelineDurationUS {
		return fmt.Errorf("%w: canonical timeline %d us at freeze, %d us at join", errDAGJoinBinding, b.timelineDurationUS, durationUS)
	}
	return nil
}

// validateRenderReceipts rejects a render branch that replaced or rewrote a
// receipt certified before the fan-out was deferred. New receipts may appear
// (that is the point of the join); existing variant identities may not change.
func (b dagJoinBinding) validateRenderReceipts(live *contract.GenerateResult) error {
	if live == nil {
		return fmt.Errorf("%w: nil render result", errDAGJoinBinding)
	}
	for _, rendered := range live.LocalizedRenders {
		key := localizedRenderReceiptKey(rendered)
		want, frozen := b.renderReceipts[key]
		if !frozen {
			continue
		}
		if got := localizedRenderReceiptValue(rendered); got != want {
			return fmt.Errorf("%w: render receipt %q changed from %q to %q", errDAGJoinBinding, key, want, got)
		}
	}
	return nil
}

func localizedRenderReceiptKey(rendered contract.LocalizedRenderResult) string {
	return strings.Join([]string{
		rendered.SceneID,
		string(rendered.Language),
		rendered.ClipID,
		strconv.Itoa(rendered.PlacementIndex),
	}, "\x00")
}

func localizedRenderReceiptValue(rendered contract.LocalizedRenderResult) string {
	return strings.Join([]string{rendered.SHA256, rendered.CheckpointFingerprint, rendered.RenderJobID}, "\x00")
}
