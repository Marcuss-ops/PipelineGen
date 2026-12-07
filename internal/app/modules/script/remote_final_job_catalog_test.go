package script

// remote_final_job_catalog_test.go certifies the three acceptance criteria the
// social-delivery audit left open for this repository:
//
//   - a channel name resolves against the Master's unified catalog, so the render
//     path and the direct-publish path address the same destinations;
//   - two selections that land on one destination never produce a second upload;
//   - the PREPARE payload the Master receives actually carries that plan.

import (
	"context"
	"strings"
	"testing"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	scriptfinaljob "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/instaeditpublishing"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/remotejob"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/veloxsocial"
	"go.uber.org/zap"
)

func catalogTestAdapter(t *testing.T) *RemoteFinalJobAdapter {
	t.Helper()
	return &RemoteFinalJobAdapter{client: remotejob.New("https://master.example", "m2m-token")}
}

// The default source is the Master: a Master-orchestrated job can only deliver to
// what the Master's own planner resolves, so the render path must not keep a
// second view of the same accounts.
func TestPublishingCatalogDefaultsToTheMaster(t *testing.T) {
	adapter := catalogTestAdapter(t)
	catalog, err := adapter.PublishingCatalog(zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := catalog.(*veloxsocial.Client); !ok {
		t.Fatalf("catalog = %T, want the Master catalog by default", catalog)
	}
}

// The handoff client is where the Master URL and bearer already live; a second
// environment read is how the catalog and the job submit end up disagreeing.
func TestPublishingCatalogRequiresTheHandoffClient(t *testing.T) {
	if _, err := (&RemoteFinalJobAdapter{}).PublishingCatalog(zap.NewNop()); err == nil {
		t.Fatal("an adapter without a handoff client must not claim a Master catalog")
	}
}

func TestPublishingCatalogCanBeForcedToInstaEdit(t *testing.T) {
	t.Setenv("VELOX_FINAL_JOB_SOCIAL_CATALOG", "instaedit")
	t.Setenv("INSTAEDIT_PUBLISHING_API_KEY", "workspace-key")
	t.Setenv("INSTAEDIT_PUBLISHING_WORKSPACE_ID", "5")
	catalog, err := catalogTestAdapter(t).PublishingCatalog(zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := catalog.(*instaeditpublishing.Client); !ok {
		t.Fatalf("catalog = %T, want the legacy InstaEdit catalog when forced", catalog)
	}
}

// Forcing the legacy source without credentials is "no name resolution", not a
// boot failure: payloads that name destination ids explicitly keep working.
func TestPublishingCatalogForcedToInstaEditWithoutCredentialsIsOptional(t *testing.T) {
	t.Setenv("VELOX_FINAL_JOB_SOCIAL_CATALOG", "instaedit")
	t.Setenv("INSTAEDIT_PUBLISHING_API_KEY", "")
	catalog, err := catalogTestAdapter(t).PublishingCatalog(zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	if catalog != nil {
		t.Fatalf("catalog = %T, want nil without publishing credentials", catalog)
	}
}

func TestPublishingCatalogRejectsAnUnknownSource(t *testing.T) {
	t.Setenv("VELOX_FINAL_JOB_SOCIAL_CATALOG", "youtube-data-api")
	_, err := catalogTestAdapter(t).PublishingCatalog(zap.NewNop())
	if err == nil || !strings.Contains(err.Error(), "master or instaedit") {
		t.Fatalf("error = %v, want the accepted values named", err)
	}
}

// Two channel names that the catalog maps to ONE destination are the case the
// payload validator cannot see. Attaching both would upload the same video to the
// same channel twice, so the handoff must refuse before PREPARE is sent.
func TestResolvedChannelNamesCannotDeliverTwiceToOneDestination(t *testing.T) {
	t.Setenv("VELOX_FINAL_JOB_DRIVE_DESTINATION_ID", "")
	catalog := &fakePublishingCatalog{ids: map[string]string{
		"Storie Italiane":   "instaedit_extdst_storie",
		"Storie Italiane 2": "instaedit_extdst_storie",
	}}
	adapter := &RemoteFinalJobAdapter{publishingCatalog: catalog}
	request := scriptgen.GenerateRequest{PublishingTargets: []scriptgen.PublishingTarget{
		{WorkspaceID: 5, Platform: "youtube", ChannelName: "Storie Italiane"},
		{WorkspaceID: 5, Platform: "youtube", ChannelName: "Storie Italiane 2"},
	}}

	targets, err := adapter.resolvePublishingTargets(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 2 || targets[0].DestinationID != targets[1].DestinationID {
		t.Fatalf("targets = %+v, want two names resolving to one destination", targets)
	}

	prepare := scriptgen.FinalJobPrepareV1{RenderOnly: true}
	err = attachFinalJobDeliveryPlan(&prepare, request, nil, false, targets)
	if err == nil || !strings.Contains(err.Error(), "delivered once") {
		t.Fatalf("error = %v, want the duplicate destination rejected", err)
	}
	if len(prepare.DeliveryPlan) != 0 || !prepare.RenderOnly {
		t.Fatalf("rejected plan must leave PREPARE untouched: plan=%+v render_only=%v", prepare.DeliveryPlan, prepare.RenderOnly)
	}
}

// The plan is only real if the master payload carries it: render_only must be
// false, or the Master replaces the whole delivery envelope with the render-only
// marker and the video never leaves the worker.
func TestFinalJobPreparePayloadCarriesTheSocialDeliveryPlan(t *testing.T) {
	t.Setenv("VELOX_FINAL_JOB_DRIVE_DESTINATION_ID", "")
	request := scriptgen.GenerateRequest{
		Title: "La storia di Roma",
		PublicationMetadata: &scriptgen.PublicationMetadata{
			Title:         "La storia di Roma",
			PrivacyStatus: "private",
		},
	}
	prepare := scriptgen.FinalJobPrepareV1{
		IdempotencyKey: "run-1:1", JobType: "video.render.v2", RenderOnly: true,
		VideoName: "final", ScriptText: "La storia di Roma.",
	}
	targets := []scriptgen.PublishingTarget{
		{DestinationID: "instaedit_extdst_storie"},
		{DestinationID: "instaedit_extdst_documentari"},
	}
	if err := attachFinalJobDeliveryPlan(&prepare, request, nil, false, targets); err != nil {
		t.Fatal(err)
	}
	payload, _, err := scriptfinaljob.MasterPayloadsOf(prepare, scriptfinaljob.FinalizeEnvelopeV1{})
	if err != nil {
		t.Fatal(err)
	}
	if renderOnly, ok := payload["render_only"].(bool); !ok || renderOnly {
		t.Fatalf("render_only = %#v, want false with a social plan", payload["render_only"])
	}
	entries, ok := payload["delivery_plan"].([]any)
	if !ok || len(entries) != 2 {
		t.Fatalf("delivery_plan = %#v, want one entry per channel", payload["delivery_plan"])
	}
	for index, destination := range []string{"instaedit_extdst_storie", "instaedit_extdst_documentari"} {
		entry, ok := entries[index].(map[string]any)
		if !ok {
			t.Fatalf("delivery_plan[%d] = %#v, want an entry object", index, entries[index])
		}
		if entry["destination_id"] != destination {
			t.Fatalf("delivery_plan[%d].destination_id = %v, want %s", index, entry["destination_id"], destination)
		}
		metadata, ok := entry["metadata"].(map[string]any)
		if !ok || metadata["privacy_status"] != "private" {
			t.Fatalf("delivery_plan[%d].metadata = %#v, want the requested privacy", index, entry["metadata"])
		}
	}
}
