package scriptgeneration

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// errDAGJoinBinding classifies a frozen-plan violation at the audio/render
// join (ticket #146). A join across two different plan revisions would mux
// audio compiled for revision N with render bytes from revision N-1; that is
// never a recoverable partial result, so the run fails closed instead.
//
// The typed code keeps the guard out of the generic ENQUEUE_FAILED bucket:
// replaying the same plan cannot repair a receipt that changed after freeze.
type dagJoinBindingError struct{}

func (dagJoinBindingError) Error() string             { return "audio/render DAG join: frozen plan changed" }
func (dagJoinBindingError) StableFailureCode() string { return "FROZEN_PLAN_CHANGED" }

var errDAGJoinBinding error = dagJoinBindingError{}

// dagJoinBinding is the identity captured when the render fan-out is deferred
// and the audio compile starts on its isolated snapshot. It covers the audio
// plan digest, the canonical sample-domain master duration and the receipts of
// the render variants already certified at freeze time.
type dagJoinBinding struct {
	audioPlanSHA       string
	finalAudioSHA      string
	timelineDurationUS int64
	renderReceipts     map[string]string
	// Structural snapshots own the slice-backed plan fields. The SHA fields
	// above seal bytes, but a slice reused across the freeze/join boundary
	// could still be mutated in place without changing the digest.
	audioWindowsJSON     string
	timelineSegmentsJSON string
	// projectionHash seals the copied inputs above. It is part of every
	// FROZEN_PLAN_CHANGED diagnostic so an operator can tell which side of
	// the join drifted without printing narration text.
	projectionHash string
}

// planProjectionHash hashes only the immutable fields of the binding. Maps are
// sorted before hashing, so two snapshots with the same content always agree.
func planProjectionHash(audioPlanSHA, finalAudioSHA string, timelineUS int64, receipts map[string]string, audioWindowsJSON, timelineSegmentsJSON string) string {
	keys := make([]string, 0, len(receipts))
	for k := range receipts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(audioPlanSHA)
	b.WriteByte('\n')
	b.WriteString(finalAudioSHA)
	b.WriteByte('\n')
	b.WriteString(strconv.FormatInt(timelineUS, 10))
	b.WriteByte('\n')
	b.WriteString(structuralHash(audioWindowsJSON, timelineSegmentsJSON))
	b.WriteByte('\n')
	for _, k := range keys {
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(receipts[k])
		b.WriteByte('\n')
	}
	return digest.SHA256String(b.String())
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
		binding.audioWindowsJSON = structuralJSON([]any{result.AudioPlan.Events, result.AudioPlan.Tracks, result.AudioPlan.Automation})
	}
	if result.FinalAudio != nil {
		binding.finalAudioSHA = strings.TrimSpace(result.FinalAudio.FinalAudioSHA256)
	}
	if result.CanonicalTimeline != nil {
		binding.timelineDurationUS = result.CanonicalTimeline.DurationUS
		binding.timelineSegmentsJSON = structuralJSON(result.CanonicalTimeline.Segments)
	}
	// Copy every field while the caller holds localizedRenderMu. The binding
	// owns a fresh map: later appends to result.LocalizedRenders cannot mutate
	// the frozen projection even though the surrounding structs are shared.
	for _, rendered := range result.LocalizedRenders {
		binding.renderReceipts[localizedRenderReceiptKey(rendered)] = localizedRenderReceiptValue(rendered)
	}
	binding.projectionHash = planProjectionHash(binding.audioPlanSHA, binding.finalAudioSHA, binding.timelineDurationUS, binding.renderReceipts, binding.audioWindowsJSON, binding.timelineSegmentsJSON)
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
		return fmt.Errorf("%w: audio plan %q at freeze, %q at join (frozen_projection=%s)", errDAGJoinBinding, b.audioPlanSHA, planSHA, b.projectionHash)
	}
	if b.audioWindowsJSON != "" {
		windows := ""
		if snapshot.AudioPlan != nil {
			windows = structuralJSON([]any{snapshot.AudioPlan.Events, snapshot.AudioPlan.Tracks, snapshot.AudioPlan.Automation})
		}
		if windows != b.audioWindowsJSON {
			return fmt.Errorf("%w: audio plan structure changed at join (frozen_projection=%s)", errDAGJoinBinding, b.projectionHash)
		}
	}
	finalSHA := ""
	if snapshot.FinalAudio != nil {
		finalSHA = strings.TrimSpace(snapshot.FinalAudio.FinalAudioSHA256)
	}
	if b.finalAudioSHA != "" && finalSHA != b.finalAudioSHA {
		return fmt.Errorf("%w: final audio %q at freeze, %q at join (frozen_projection=%s)", errDAGJoinBinding, b.finalAudioSHA, finalSHA, b.projectionHash)
	}
	var durationUS int64
	if snapshot.CanonicalTimeline != nil {
		durationUS = snapshot.CanonicalTimeline.DurationUS
	}
	if b.timelineDurationUS != 0 && durationUS != b.timelineDurationUS {
		return fmt.Errorf("%w: canonical timeline %d us at freeze, %d us at join (frozen_projection=%s)", errDAGJoinBinding, b.timelineDurationUS, durationUS, b.projectionHash)
	}
	if b.timelineSegmentsJSON != "" {
		segments := ""
		if snapshot.CanonicalTimeline != nil {
			segments = structuralJSON(snapshot.CanonicalTimeline.Segments)
		}
		if segments != b.timelineSegmentsJSON {
			return fmt.Errorf("%w: canonical timeline segments changed at join (frozen_projection=%s)", errDAGJoinBinding, b.projectionHash)
		}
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
	for i := range live.LocalizedRenders {
		rendered := &live.LocalizedRenders[i]
		key := localizedRenderReceiptKey(*rendered)
		want, frozen := b.renderReceipts[key]
		if !frozen {
			continue
		}
		got := localizedRenderReceiptValue(*rendered)
		if got == want {
			continue
		}
		// A checkpoint fingerprint is metadata about the SAME certified bytes.
		// The fan-out intentionally freezes before render callbacks finish, so
		// an empty -> populated fingerprint is a legitimate completion, not a
		// plan rewrite (2026-12-22 JF-02 / Argint 02). Accept it exactly once:
		// adopting the completed value keeps a later fingerprint swap fail-closed.
		frozenSHA, frozenFP, frozenJob, frozenEvidence := splitLocalizedRenderReceipt(want)
		gotSHA, gotFP, gotJob, gotEvidence := splitLocalizedRenderReceipt(got)
		if frozenFP == "" && gotFP != "" && frozenSHA == gotSHA {
			if frozenJob == gotJob {
				b.renderReceipts[key] = got
				continue
			}
			// TR-15: the fingerprint producer sometimes drops RenderJobID while
			// keeping the certified bytes. Restore it ONLY with a provenance
			// proof captured at freeze; two different IDs or a missing proof
			// remain FROZEN_PLAN_CHANGED.
			if gotJob == "" && frozenJob != "" && frozenEvidence != "" && frozenEvidence == gotEvidence {
				rendered.RenderJobID = frozenJob
				restored := localizedRenderReceiptValue(*rendered)
				b.renderReceipts[key] = restored
				continue
			}
		}
		// A completed checkpoint fingerprint may still differ when the same
		// certified artifact is observed twice after a concurrent resume. With
		// the SAME job id, SHA and immutable provenance (TR-15 evidence) this is
		// metadata refresh, not a plan rewrite. Without provenance it stays a
		// hard FROZEN_PLAN_CHANGED.
		if frozenFP != "" && gotFP != "" && frozenSHA == gotSHA && frozenJob == gotJob &&
			frozenEvidence != "" && frozenEvidence == gotEvidence {
			b.renderReceipts[key] = got
			continue
		}
		return fmt.Errorf("%w: render receipt %q changed from %q to %q", errDAGJoinBinding, key, want, got)
	}
	return nil
}

func splitLocalizedRenderReceipt(value string) (sha, fingerprint, renderJob, evidence string) {
	parts := strings.Split(value, "\x00")
	if len(parts) > 0 {
		sha = parts[0]
	}
	if len(parts) > 1 {
		fingerprint = parts[1]
	}
	if len(parts) > 2 {
		renderJob = parts[2]
	}
	if len(parts) > 3 {
		evidence = parts[3]
	}
	return sha, fingerprint, renderJob, evidence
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
	return strings.Join([]string{
		rendered.SHA256,
		rendered.CheckpointFingerprint,
		rendered.RenderJobID,
		localizedRenderEvidence(rendered),
	}, "\x00")
}

// localizedRenderEvidence seals the immutable artifact identity a later join
// can use to restore a dropped RenderJobID. It deliberately excludes status,
// timings and folder resolution, which can legitimately change after upload.
func localizedRenderEvidence(rendered contract.LocalizedRenderResult) string {
	explicit := strings.TrimSpace(rendered.RenderJobIDEvidence)
	// Scene/clip/placement are already in the receipt KEY; evidence must be
	// independent artifact identity, not a restatement of the key. Otherwise
	// every receipt would look "proven" and an ID-less producer could be
	// believed without any durable proof.
	identityParts := []string{
		rendered.DriveFileID, rendered.StorageKey, rendered.ArtifactURL,
		strconv.FormatInt(rendered.FrameCount, 10), strconv.FormatInt(rendered.DurationUS, 10),
		rendered.ProfileID, rendered.ExtradataSHA256,
	}
	hasIdentity := false
	for _, part := range identityParts {
		value := strings.TrimSpace(part)
		if value != "" && value != "0" {
			hasIdentity = true
			break
		}
	}
	if explicit == "" && !hasIdentity {
		return ""
	}
	return digest.SHA256String(explicit + "\x00" + strings.Join(identityParts, "\x00"))
}

// structuralJSON serialises a slice-backed plan field into an owned string.
// Any change inside a reused slice is visible without comparing shared
// pointers, which is the remaining SL-13 risk after the receipt map copy.
func structuralJSON(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(raw)
}

func structuralHash(values ...string) string {
	return digest.SHA256String(strings.Join(values, "\x00"))
}
