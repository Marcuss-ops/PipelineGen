package script

import (
	"context"
	"testing"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

type stubFinalSubmitter struct {
	calls int
	local bool
}

func (s *stubFinalSubmitter) SubmitFinalJob(_ context.Context, runID string, _ scriptgen.GenerateRequest, _ *scriptgen.GenerateResult) (scriptgen.RemoteFinalJobResult, error) {
	s.calls++
	status := "SUCCEEDED"
	if s.local {
		status = "SUCCEEDED-loc"
	}
	return scriptgen.RemoteFinalJobResult{JobID: "stub-" + runID, Status: status}, nil
}

type stubLocalSubmitter struct {
	stubFinalSubmitter
	assemblable bool
}

func (s *stubLocalSubmitter) CanAssemble(*scriptgen.GenerateResult) bool { return s.assemblable }

func TestFinalizationModeAutoPicksLocalForClipOnly(t *testing.T) {
	remote := &stubFinalSubmitter{}
	local := &stubLocalSubmitter{stubFinalSubmitter: stubFinalSubmitter{local: true}, assemblable: true}
	switcher, err := NewFinalizationModeSubmitter("auto", remote, local, nil)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := switcher.SubmitFinalJob(context.Background(), "run-1", scriptgen.GenerateRequest{FinalJob: true}, &scriptgen.GenerateResult{})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Status != "SUCCEEDED-loc" || local.calls != 1 || remote.calls != 0 {
		t.Fatalf("auto did not pick local: receipt=%+v local=%d remote=%d", receipt, local.calls, remote.calls)
	}
}

func TestFinalizationModeAutoFallsBackToRemoteForOverlays(t *testing.T) {
	remote := &stubFinalSubmitter{}
	local := &stubLocalSubmitter{stubFinalSubmitter: stubFinalSubmitter{local: true}, assemblable: false}
	switcher, err := NewFinalizationModeSubmitter("auto", remote, local, nil)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := switcher.SubmitFinalJob(context.Background(), "run-2", scriptgen.GenerateRequest{FinalJob: true}, &scriptgen.GenerateResult{})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Status != "SUCCEEDED" || local.calls != 0 || remote.calls != 1 {
		t.Fatalf("auto did not fall back to remote: receipt=%+v local=%d remote=%d", receipt, local.calls, remote.calls)
	}
}

func TestFinalizationModeLocalFailsClosedOnNonAssemblablePlan(t *testing.T) {
	remote := &stubFinalSubmitter{}
	local := &stubLocalSubmitter{stubFinalSubmitter: stubFinalSubmitter{local: true}, assemblable: false}
	switcher, err := NewFinalizationModeSubmitter("local", remote, local, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := switcher.SubmitFinalJob(context.Background(), "run-3", scriptgen.GenerateRequest{FinalJob: true}, &scriptgen.GenerateResult{}); err == nil {
		t.Fatal("mode=local must fail closed when the plan cannot be assembled locally")
	}
	if local.calls != 0 || remote.calls != 0 {
		t.Fatalf("fail-closed mode must not publish anywhere: local=%d remote=%d", local.calls, remote.calls)
	}
}

func TestFinalizationModeRejectsUnknownValue(t *testing.T) {
	if _, err := NewFinalizationModeSubmitter("bogus", &stubFinalSubmitter{}, &stubLocalSubmitter{}, nil); err == nil {
		t.Fatal("unknown finalization mode must be rejected")
	}
}

func TestFinalizationModeAutoRoutesMixedAndStockToRemote(t *testing.T) {
	cases := []struct {
		name string
		req  scriptgen.GenerateRequest
	}{
		{name: "mixed", req: scriptgen.GenerateRequest{FinalJob: true, MediaMode: scriptpkg.MediaModeMixed}},
		{name: "stock_only", req: scriptgen.GenerateRequest{FinalJob: true, MediaMode: scriptpkg.MediaModeStockOnly}},
		{name: "stock_bindings", req: scriptgen.GenerateRequest{FinalJob: true, StockBindings: []scriptpkg.StockBindingInput{{SceneID: "nar-01"}}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			remote := &stubFinalSubmitter{}
			local := &stubLocalSubmitter{stubFinalSubmitter: stubFinalSubmitter{local: true}, assemblable: true}
			switcher, err := NewFinalizationModeSubmitter("auto", remote, local, nil)
			if err != nil {
				t.Fatal(err)
			}
			receipt, err := switcher.SubmitFinalJob(context.Background(), "run-mixed", tc.req, &scriptgen.GenerateResult{})
			if err != nil {
				t.Fatal(err)
			}
			if receipt.Status != "SUCCEEDED" || local.calls != 0 || remote.calls != 1 {
				t.Fatalf("%s must route to remote Master: receipt=%+v local=%d remote=%d", tc.name, receipt, local.calls, remote.calls)
			}
		})
	}
}

func TestFinalizationModeLocalRejectsMixedAndStock(t *testing.T) {
	remote := &stubFinalSubmitter{}
	local := &stubLocalSubmitter{stubFinalSubmitter: stubFinalSubmitter{local: true}, assemblable: true}
	switcher, err := NewFinalizationModeSubmitter("local", remote, local, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := switcher.SubmitFinalJob(context.Background(), "run-mixed-local", scriptgen.GenerateRequest{FinalJob: true, MediaMode: scriptpkg.MediaModeMixed}, &scriptgen.GenerateResult{}); err == nil {
		t.Fatal("mode=local must reject mixed/stock plans")
	}
	if local.calls != 0 || remote.calls != 0 {
		t.Fatalf("fail-closed mode must not call either submitter: local=%d remote=%d", local.calls, remote.calls)
	}
}
