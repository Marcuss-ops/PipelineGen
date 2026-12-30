package runner

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/runstate"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"go.uber.org/zap"
)

func requiredEntityImagesRequest() contract.GenerateRequest {
	req := contract.GenerateRequest{}
	req.MediaPlan.Extraction.EntityImages.Required = true
	return req
}

func TestPreTTSImageGateRejectsZeroSelectedEntities(t *testing.T) {
	err := PreTTSImageGate(requiredEntityImagesRequest(), PrepareResult{})
	if !errors.Is(err, ErrPreTTSImageGate) {
		t.Fatalf("err = %v, want ErrPreTTSImageGate", err)
	}
	if !strings.Contains(err.Error(), "REQUIRED_ENTITY_IMAGES_ZERO_ENTITIES") {
		t.Fatalf("err = %v, want the typed rejection code", err)
	}
}

func TestPreTTSImageGateAcceptsASelectedPerson(t *testing.T) {
	prepared := PrepareResult{Annotations: map[int]*scriptpkg.SceneAnnotations{
		0: {PrimaryEntities: []scriptpkg.AnnotatedEntity{{
			Text: "Mike Tyson", CanonicalName: "Mike Tyson", Type: "PERSON",
		}}},
	}}
	if err := PreTTSImageGate(requiredEntityImagesRequest(), prepared); err != nil {
		t.Fatalf("a selected PERSON must pass the gate: %v", err)
	}

	// RJ-14: a named person with no ready portrait is not the same failure as
	// a plan with no people at all.
	prepared.Segments = []scriptpkg.VidRushSegmentResult{{
		SegmentID: "scene-0",
		Assets: scriptpkg.SegmentAssetSelection{SecondaryImages: []scriptpkg.SegmentAssetCandidate{{
			Purpose: scriptpkg.ImagePurposePortrait, Entity: "Mike Tyson",
		}}},
	}}
	err := PreTTSImageGate(requiredEntityImagesRequest(), prepared)
	if !errors.Is(err, ErrPreTTSImageGateMissingAsset) {
		t.Fatalf("err = %v, want REQUIRED_ENTITY_IMAGES_MISSING_ASSET", err)
	}
	if errors.Is(err, ErrPreTTSImageGateZeroEligiblePeople) {
		t.Fatalf("missing asset must not be reported as zero entities: %v", err)
	}

	prepared.Segments[0].Assets.SecondaryImages[0].ContentSHA256 = "abc123"
	if err := PreTTSImageGate(requiredEntityImagesRequest(), prepared); err != nil {
		t.Fatalf("a ready portrait must pass the gate: %v", err)
	}
}

func TestPreTTSImageGateAcceptsReadyPortraitInCandidatePool(t *testing.T) {
	prepared := PrepareResult{
		Annotations: map[int]*scriptpkg.SceneAnnotations{0: {PrimaryEntities: []scriptpkg.AnnotatedEntity{{
			Text: "Mike Tyson", CanonicalName: "Mike Tyson", Type: "PERSON",
		}}}},
		Segments: []scriptpkg.VidRushSegmentResult{{Assets: scriptpkg.SegmentAssetSelection{Candidates: []scriptpkg.SegmentAssetCandidate{{
			Purpose: scriptpkg.ImagePurposePortrait, Entity: "Mike Tyson", ContentSHA256: "abc123",
		}}}}},
	}
	if err := PreTTSImageGate(requiredEntityImagesRequest(), prepared); err != nil {
		t.Fatalf("a ready portrait in the candidate pool must pass the gate: %v", err)
	}
}

func TestPreTTSImageGateUsesTextWithoutCanonicalName(t *testing.T) {
	prepared := PrepareResult{Annotations: map[int]*scriptpkg.SceneAnnotations{
		0: {PrimaryEntities: []scriptpkg.AnnotatedEntity{{
			Text: "Mike Tyson", Type: "PERSON",
		}}},
	}}
	if err := PreTTSImageGate(requiredEntityImagesRequest(), prepared); err != nil {
		t.Fatalf("Text must identify a PERSON when CanonicalName is empty: %v", err)
	}
}

func TestPreTTSImageGateIgnoresOptionalPayloads(t *testing.T) {
	if err := PreTTSImageGate(contract.GenerateRequest{}, PrepareResult{}); err != nil {
		t.Fatalf("optional entity images were gated: %v", err)
	}
}

func TestPreTTSImageGateIgnoresNonPersonEntities(t *testing.T) {
	prepared := PrepareResult{Annotations: map[int]*scriptpkg.SceneAnnotations{
		0: {PrimaryEntities: []scriptpkg.AnnotatedEntity{{
			Text: "ACME", CanonicalName: "ACME", Type: "ORGANIZATION",
		}}},
	}}
	if err := PreTTSImageGate(requiredEntityImagesRequest(), prepared); err == nil {
		t.Fatal("a plan with no PERSON occurrence must not pass a required entity-image gate")
	}
}

// strictImageHost is the minimal Host surface of parallelFanOut. The embedded
// nil Host makes any accidental call to an unstubbed phase panic, so the test
// proves the gate returns before TTS is reached.
type strictImageHost struct {
	Host
	annotations map[int]*scriptpkg.SceneAnnotations
	ttsCalls    int
	failCalls   int
	failedStage runstate.Stage
	failedErr   error
}

func (h *strictImageHost) MeasurePhase(ctx context.Context, _ kernobs.StageName, fn func(context.Context) bool) bool {
	return fn(ctx)
}

func (h *strictImageHost) Checkpoint(context.Context, string, *contract.GenerateResult) error {
	return nil
}

func (h *strictImageHost) FailRunWithRetry(_ context.Context, _ string, stage runstate.Stage, err error) {
	h.failCalls++
	h.failedStage = stage
	h.failedErr = err
}

func (h *strictImageHost) Logger() *zap.Logger { return zap.NewNop() }

func (h *strictImageHost) LocalizedNLPSnapshot(*contract.GenerateResult) *contract.GenerateResult {
	return &contract.GenerateResult{}
}

func (h *strictImageHost) AudioAssetSource() contract.AudioAssetSource { return nil }

func (h *strictImageHost) RunVidRushJoinAndPrepare(context.Context, string, contract.GenerateRequest, []SceneTextSnapshot) (PrepareResult, error) {
	return PrepareResult{Annotations: h.annotations}, nil
}

func (h *strictImageHost) ComputeLocalizedAnnotations(context.Context, contract.GenerateRequest, *contract.GenerateResult, map[int]*scriptpkg.SceneAnnotations) (map[int]map[contract.Language]*scriptpkg.SceneAnnotations, error) {
	return nil, nil
}

func (h *strictImageHost) ApplyVidRushPrepareProjections(*contract.GenerateResult, PrepareResult) {}

func (h *strictImageHost) ApplyLocalizedAnnotations(*contract.GenerateResult, map[int]map[contract.Language]*scriptpkg.SceneAnnotations) {
}

func (h *strictImageHost) RunVoiceoverPhase(context.Context, string, contract.GenerateRequest, scriptpkg.ArtifactRoutingContext, scriptpkg.ExecutionContext, int, *contract.GenerateResult) bool {
	h.ttsCalls++
	return true
}

func TestStrictEntityImagesFailBeforeTTSPays(t *testing.T) {
	host := &strictImageHost{}
	execution := &Execution{
		host:   host,
		ctx:    context.Background(),
		runID:  "run-bel-08",
		req:    requiredEntityImagesRequest(),
		result: &contract.GenerateResult{},
	}
	if execution.parallelFanOut() {
		t.Fatal("a strict run with zero selected entities must fail")
	}
	if host.ttsCalls != 0 {
		t.Fatalf("TTS ran %d time(s) before the gate rejected the run", host.ttsCalls)
	}
	if !errors.Is(host.failedErr, ErrPreTTSImageGate) {
		t.Fatalf("failed with %v, want ErrPreTTSImageGate", host.failedErr)
	}
	if host.failedStage != runstate.StageGeneratingVoiceovers {
		t.Fatalf("failed stage = %q, want GENERATING_VOICEOVERS", host.failedStage)
	}
}
