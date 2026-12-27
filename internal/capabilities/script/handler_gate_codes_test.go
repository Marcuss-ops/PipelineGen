package script

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestPreflightReportsTypedGateErrorForDurationBudget(t *testing.T) {
	body := `{
  "version": 3,
  "items": [{
    "id": "item-1", "language": "it", "title": "Durata",
    "source": {"type": "text", "topic": "durata", "source_text": "testo"},
    "script_params": {
      "min_duration_ms": 16200000, "max_duration_ms": 18000000,
      "segments": [{"id": "s1", "kind": "narration", "topic": "durata", "target_words": 180}]
    },
    "output": {"render": {"enabled": true}}
  }]
}`
	rec := postFinalJobPreflight(t, body)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var decoded struct {
		GateErrors []struct {
			Code string `json:"code"`
		} `json:"gate_errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("decode: %v body=%s", err, rec.Body.String())
	}
	found := false
	for _, gate := range decoded.GateErrors {
		if gate.Code == "DURATION_BUDGET_FAILED" {
			found = true
		}
	}
	if !found {
		t.Fatalf("gate_errors missing DURATION_BUDGET_FAILED: %s", rec.Body.String())
	}
}

func TestWriteGateErrorsChoosesPrimaryCodeAndMultiCode(t *testing.T) {
	ginRec := newTestRecorder()
	c := newTestGinContext(ginRec)
	writeGateErrors(c, gateErrorsFromMessages([]string{"DURATION_BUDGET_SHORTFALL: x"}))
	if ginRec.Code != http.StatusUnprocessableEntity || !strings.Contains(ginRec.Body.String(), `"code":"DURATION_BUDGET_FAILED"`) {
		t.Fatalf("single gate: status=%d body=%s", ginRec.Code, ginRec.Body.String())
	}
	rec2 := newTestRecorder()
	c2 := newTestGinContext(rec2)
	writeGateErrors(c2, gateErrorsFromMessages([]string{"DURATION_BUDGET_SHORTFALL: x", "FINAL_JOB_CAPABILITY_UNAVAILABLE: y"}))
	if !strings.Contains(rec2.Body.String(), `"code":"MULTIPLE_GATE_FAILURES"`) {
		t.Fatalf("multi gate: %s", rec2.Body.String())
	}
}

func TestGateErrorsIncludeFinalJobCapabilityCode(t *testing.T) {
	SetFinalJobCapabilityProbe(func(context.Context, scriptgen.GenerateRequest) error {
		return errors.New("no capable lane")
	})
	defer SetFinalJobCapabilityProbe(nil)
	env := &scriptpkg.GenerationEnvelopeV2{
		Version:  3,
		FinalJob: true,
		Items: []scriptpkg.GenerationItemV2{{
			ID: "item-1", Language: "it", Title: "Test",
			Source: scriptpkg.SourceSpec{Type: "text", Topic: "t"},
		}},
	}
	var report preflightReport
	collectFinalJobCapabilities(context.Background(), env, &report)
	errs := gateErrorsFromMessages(report.Errors)
	if len(errs) == 0 || errs[0].Code != "FINAL_JOB_CAPABILITY_FAILED" {
		t.Fatalf("gate codes = %+v errors=%v", errs, report.Errors)
	}
}
