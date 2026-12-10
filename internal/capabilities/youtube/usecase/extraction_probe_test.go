package usecase

import (
	"context"
	"strings"
	"testing"

	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
)

// TestBuildSegmentCommand_ProbeSkipsRegistration pins ticket 24: probe and
// register=false must travel to the segment pipeline as SkipRegister, so the
// cut never reaches the catalog writer/outbox.
func TestBuildSegmentCommand_ProbeSkipsRegistration(t *testing.T) {
	no := false
	cases := []youtubetypes.ExtractRequest{
		{Probe: true},
		{Register: &no},
	}
	for _, req := range cases {
		cmd := buildSegmentCommand(&req, youtubetypes.Segment{}, 0, "vid", "/tmp", "", "", "", true, nil)
		if !cmd.SkipRegister {
			t.Fatalf("probe=%v register=%v did not set SkipRegister", req.Probe, req.Register)
		}
	}
}

// TestExtract_ProbeRejectsProductionDestination pins the guardrail: a probe
// may not be pointed at an operator Drive folder.
func TestExtract_ProbeRejectsProductionDestination(t *testing.T) {
	svc := &ExtractionService{}
	_, err := svc.Extract(context.Background(), &youtubetypes.ExtractRequest{
		URL:   "https://www.youtube.com/watch?v=abc12345678",
		Probe: true,
		Destination: &youtubetypes.DestinationRequest{
			FolderID: "1s5dNl6a5PvmtoKcWxtYqeorneTFGzJ6l",
		},
	})
	if err == nil || !strings.Contains(err.Error(), "probe/register=false") {
		t.Fatalf("probe to production folder: err=%v, want guardrail rejection", err)
	}
}
