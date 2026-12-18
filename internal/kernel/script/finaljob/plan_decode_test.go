package finaljob

import (
	"encoding/json"
	"errors"
	"testing"
)

func validPlanForCodec() CompiledPlanV2 {
	return CompiledPlanV2{
		PlanVersion: 2, TimelineRevision: 1, TimelineSHA256: "abc",
		DurationUS: 24_000_000,
		Output: PlanOutput{Container: "mp4", VideoCodec: "h264", Width: 1920, Height: 1080,
			FPSNum: 24, FPSDen: 1, PixelFormat: "yuv420p", ClosedGOP: true},
		FinalAudio: PlanAudio{Mode: "final_mix", AssetID: "final-audio", SHA256: "a", SizeBytes: 1, DurationUS: 24_000_000},
		Assets:     []PlanAsset{},
	}
}

func TestDecodePlanV2StrictRejectsMalformedAndUnknownField(t *testing.T) {
	if _, err := DecodePlanV2Strict([]byte(`{"plan_version":`), DefaultMasterCapabilities()); err == nil {
		t.Fatal("malformed JSON accepted")
	} else {
		var pe *PlanContractError
		if !errors.As(err, &pe) || pe.Code != "plan_json_invalid" {
			t.Fatalf("err = %v, want plan_json_invalid", err)
		}
	}
	raw, _ := json.Marshal(validPlanForCodec())
	withUnknown := string(raw[:len(raw)-1]) + `,"future_field":1}`
	if _, err := DecodePlanV2Strict([]byte(withUnknown), DefaultMasterCapabilities()); err == nil {
		t.Fatal("unknown field accepted")
	} else {
		var pe *PlanContractError
		if !errors.As(err, &pe) || pe.Code != "unknown_field" {
			t.Fatalf("err = %v, want unknown_field", err)
		}
	}
}

func TestDecodePlanV2StrictNegotiatesVersionAndCapabilities(t *testing.T) {
	plan := validPlanForCodec()
	plan.PlanVersion = 3
	raw, _ := json.Marshal(plan)
	if _, err := DecodePlanV2Strict(raw, DefaultMasterCapabilities()); err == nil {
		t.Fatal("unsupported plan version accepted")
	} else {
		var pe *PlanContractError
		if !errors.As(err, &pe) || pe.Code != "schema_version_unsupported" {
			t.Fatalf("err = %v, want schema_version_unsupported", err)
		}
	}
	plan = validPlanForCodec()
	plan.Output.VideoCodec = "hevc"
	raw, _ = json.Marshal(plan)
	if _, err := DecodePlanV2Strict(raw, DefaultMasterCapabilities()); err == nil {
		t.Fatal("unsupported codec accepted")
	} else {
		var pe *PlanContractError
		if !errors.As(err, &pe) || pe.Code != "capability_unsupported" {
			t.Fatalf("err = %v, want capability_unsupported", err)
		}
	}
	plan = validPlanForCodec()
	plan.Output.ClosedGOP = false
	raw, _ = json.Marshal(plan)
	if _, err := DecodePlanV2Strict(raw, DefaultMasterCapabilities()); err == nil {
		t.Fatal("open GOP accepted by copy-only assembler")
	}
}

func TestDecodePlanV2StrictValidPlanRoundTrips(t *testing.T) {
	raw, _ := json.Marshal(validPlanForCodec())
	plan, err := DecodePlanV2Strict(raw, DefaultMasterCapabilities())
	if err != nil {
		t.Fatalf("valid plan rejected: %v", err)
	}
	if plan.PlanVersion != 2 || plan.Output.VideoCodec != "h264" {
		t.Fatalf("decoded plan = %+v", plan)
	}
}
