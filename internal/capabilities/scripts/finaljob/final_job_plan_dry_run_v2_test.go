package finaljob

import (
	"encoding/json"
	"reflect"
	"testing"

	kerneljob "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

func strictFixture(t *testing.T) ([]byte, []kerneljob.RuntimeAssetV1) {
	t.Helper()
	plan, assets := dryRunFixture(t)
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	return raw, assets
}

func TestStrictDryRunPassesSealedPlanAndIsPure(t *testing.T) {
	raw, assets := strictFixture(t)
	before := append([]byte(nil), raw...)
	report := DryRunFinalJobPlanStrict(raw, assets, kerneljob.DefaultMasterCapabilities())
	if err := report.Error(); err != nil {
		t.Fatalf("strict dry-run refused valid fixture: %v", err)
	}
	if !report.OK() {
		t.Fatalf("report = %+v, want OK", report)
	}
	if !reflect.DeepEqual(raw, before) {
		t.Fatal("dry-run mutated the plan JSON")
	}
	// Idempotent: two runs produce the same verdict.
	again := DryRunFinalJobPlanStrict(raw, assets, kerneljob.DefaultMasterCapabilities())
	if again.OK() != report.OK() || len(again.Issues) != len(report.Issues) {
		t.Fatalf("second run diverged: %+v vs %+v", again, report)
	}
}

func TestStrictDryRunRejectsMalformedAndUnknownJSON(t *testing.T) {
	report := DryRunFinalJobPlanStrict([]byte(`{"plan_version":`), nil, kerneljob.DefaultMasterCapabilities())
	if report.OK() || !hasDryRunIssue(report, DryRunCodePlanJSONInvalid, "$") {
		t.Fatalf("malformed JSON = %+v, want %s", report, DryRunCodePlanJSONInvalid)
	}
	raw, assets := strictFixture(t)
	unknown := string(raw[:len(raw)-1]) + `,"future_field":1}`
	report = DryRunFinalJobPlanStrict([]byte(unknown), assets, kerneljob.DefaultMasterCapabilities())
	if report.OK() || !hasDryRunIssue(report, DryRunCodeUnknownField, "") {
		t.Fatalf("unknown field = %+v, want %s", report, DryRunCodeUnknownField)
	}
}

func TestStrictDryRunRejectsSchemaVersionAndUnsupportedCapability(t *testing.T) {
	plan, assets := dryRunFixture(t)
	plan.PlanVersion = 3
	raw, _ := json.Marshal(plan)
	report := DryRunFinalJobPlanStrict(raw, assets, kerneljob.DefaultMasterCapabilities())
	if report.OK() || !hasDryRunIssue(report, DryRunCodeSchemaVersion, "plan_version") {
		t.Fatalf("schema version = %+v, want %s", report, DryRunCodeSchemaVersion)
	}
	plan, assets = dryRunFixture(t)
	plan.Output.VideoCodec = "hevc"
	raw, _ = json.Marshal(plan)
	report = DryRunFinalJobPlanStrict(raw, assets, kerneljob.DefaultMasterCapabilities())
	if report.OK() || !hasDryRunIssue(report, DryRunCodeCapability, "output.video_codec") {
		t.Fatalf("capability = %+v, want %s", report, DryRunCodeCapability)
	}
}

func TestStrictDryRunRejectsShortAudioAndMixedAvcC(t *testing.T) {
	plan, assets := dryRunFixture(t)
	plan.FinalAudio.DurationUS = plan.DurationUS - 5000
	raw, _ := json.Marshal(plan)
	report := DryRunFinalJobPlanStrict(raw, assets, kerneljob.DefaultMasterCapabilities())
	if report.OK() || !hasDryRunIssue(report, DryRunCodeAudioTimeline, "final_audio.duration_us") {
		t.Fatalf("short audio = %+v, want %s", report, DryRunCodeAudioTimeline)
	}
	plan, assets = dryRunFixture(t)
	raw, _ = json.Marshal(plan)
	assets[0].Additional["extradata_sha256"] = json.RawMessage(`"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"`)
	mixed := append([]kerneljob.RuntimeAssetV1(nil), assets...)
	extra := assets[0]
	extra.AssetID = "second-codec"
	extra.SHA256 = "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
	extra.Additional = map[string]json.RawMessage{
		"extradata_sha256": json.RawMessage(`"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"`),
	}
	mixed = append(mixed, extra)
	report = DryRunFinalJobPlanStrict(raw, mixed, kerneljob.DefaultMasterCapabilities())
	if report.OK() || !hasDryRunIssue(report, DryRunCodeMixedAvcC, "runtime_assets") {
		t.Fatalf("mixed avcC = %+v, want %s", report, DryRunCodeMixedAvcC)
	}
}
