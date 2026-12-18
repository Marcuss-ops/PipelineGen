package finaljob

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	kerneljob "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

// Strict dry-run codes (ticket #140). They are stable JSON codes: a caller
// distinguishes a schema/capability refusal from a plan-content refusal
// without parsing sentences.
const (
	DryRunCodePlanJSONInvalid = "PLAN_JSON_INVALID"
	DryRunCodeUnknownField    = "PLAN_UNKNOWN_FIELD"
	DryRunCodeSchemaVersion   = "PLAN_SCHEMA_VERSION_UNSUPPORTED"
	DryRunCodeCapability      = "MASTER_CAPABILITY_UNSUPPORTED"
	DryRunCodeAudioTimeline   = "AUDIO_TIMELINE_SHORT"
	DryRunCodeMixedAvcC       = "MIXED_AVCC_IDENTITY"
)

// DryRunFinalJobPlanStrict decodes the plan JSON with DisallowUnknownFields,
// negotiates the capability profile, runs the full content dry-run and adds
// the audio-timeline + mixed-avcC admission checks. It is pure/idempotent: no
// render, transfer, upload or remote job creation happens here, so a known
// deterministic refusal returns before any GPU work is submitted.
func DryRunFinalJobPlanStrict(rawPlan []byte, runtimeAssets []kerneljob.RuntimeAssetV1, caps kerneljob.CapabilityProfile) DryRunReport {
	if caps.SchemaVersion == "" {
		caps = kerneljob.DefaultMasterCapabilities()
	}
	report := DryRunReport{Checks: []string{
		"schema_version", "unknown_fields", "capabilities",
		"audio_timeline", "mixed_avcc_identity",
	}}
	plan, err := kerneljob.DecodePlanV2Strict(rawPlan, caps)
	if err != nil {
		code, field, message := classifyPlanContractError(err)
		report.add(code, field, "%s", message)
		return report
	}
	base := DryRunFinalJobPlan(plan, runtimeAssets)
	base.Checks = append(report.Checks, base.Checks...)
	// Audio timeline must match the Master V2 tolerance: shorter than the
	// canonical timeline by more than 1ms (or padding beyond 65ms) is a
	// deterministic refusal, not a late assembly failure.
	delta := plan.FinalAudio.DurationUS - plan.DurationUS
	if delta < -1000 || delta > 65_000 {
		base.add(DryRunCodeAudioTimeline, "final_audio.duration_us",
			"final audio duration %dus differs from plan timeline %dus by %dus (allowed [-1000,+65000])",
			plan.FinalAudio.DurationUS, plan.DurationUS, delta)
	}
	if plan.FinalAudio.SampleRateHz != 0 && plan.FinalAudio.SampleRateHz != 48000 {
		base.add(DryRunCodeAudioTimeline, "final_audio.sample_rate_hz",
			"final audio sample rate %dHz is not the canonical 48000Hz", plan.FinalAudio.SampleRateHz)
	}
	if plan.FinalAudio.Channels != 0 && plan.FinalAudio.Channels != 2 {
		base.add(DryRunCodeAudioTimeline, "final_audio.channels",
			"final audio channel count %d is not the canonical stereo 2", plan.FinalAudio.Channels)
	}
	// Mixed decoder configuration in one handoff is impossible to packet-copy:
	// the Master writes one avcC from the first input. Two distinct non-empty
	// identities must fail before submit.
	if identities := runtimeAvcCIdentities(runtimeAssets); len(identities) > 1 {
		base.add(DryRunCodeMixedAvcC, "runtime_assets",
			"runtime assets carry %d distinct avcC identities (%s); one handoff can certify only one decoder configuration",
			len(identities), strings.Join(identities, ", "))
	}
	return base
}

func classifyPlanContractError(err error) (code, field, message string) {
	var pe *kerneljob.PlanContractError
	if errors.As(err, &pe) {
		field := pe.Path
		switch pe.Code {
		case "plan_json_invalid", "plan_json_trailing":
			code = DryRunCodePlanJSONInvalid
		case "unknown_field":
			code = DryRunCodeUnknownField
		case "schema_version_unsupported":
			code = DryRunCodeSchemaVersion
		case "capability_unsupported":
			code = DryRunCodeCapability
		default:
			code = DryRunCodePlanJSONInvalid
		}
		return code, field, pe.Message
	}
	return DryRunCodePlanJSONInvalid, "$", fmt.Sprintf("%v", err)
}

func runtimeAvcCIdentities(assets []kerneljob.RuntimeAssetV1) []string {
	seen := map[string]bool{}
	for _, asset := range assets {
		raw, ok := asset.Additional["extradata_sha256"]
		if !ok {
			continue
		}
		var identity string
		if err := json.Unmarshal(raw, &identity); err != nil {
			continue
		}
		identity = strings.ToLower(strings.TrimSpace(identity))
		if identity != "" {
			seen[identity] = true
		}
	}
	out := make([]string, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}
