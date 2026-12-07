package script

// remote_final_job_delivery_contract_test.go — the delivery contract decides
// whether the Master receives a Drive destination for the composite. `required`
// and `optional` both hand one over: the Master already holds the finished
// bytes, so it is the only actor that can upload them without the file making a
// round trip through this host. `none` asks for no copy and gets no entry.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/remotejob"
)

func TestFinalJobDeliveryPlanHonoursTheDeliveryContract(t *testing.T) {
	t.Setenv("VELOX_FINAL_JOB_DRIVE_DESTINATION_ID", "drive-destination-77")
	for _, mode := range []scriptgen.DriveDeliveryMode{scriptgen.DriveDeliveryRequired, scriptgen.DriveDeliveryOptional} {
		request := scriptgen.GenerateRequest{
			PublishFinalVideoToDrive: true,
			Title:                    "Titolo",
			Delivery:                 scriptgen.DeliverySpec{Drive: mode},
		}
		request.Render.DriveFolderID = "job-folder-1"
		if !finalJobDriveDeliveryRequested(request) {
			t.Fatalf("delivery.drive=%q must hand the composite to the Master", mode)
		}
		prepare := scriptgen.FinalJobPrepareV1{RenderOnly: true}
		if err := attachFinalJobDeliveryPlan(&prepare, request, nil, finalJobDriveDeliveryRequested(request), nil); err != nil {
			t.Fatal(err)
		}
		if len(prepare.DeliveryPlan) != 1 {
			t.Fatalf("delivery.drive=%q delivery plan = %+v, want one Drive entry", mode, prepare.DeliveryPlan)
		}
		if prepare.RenderOnly {
			t.Fatalf("delivery.drive=%q attached a plan but left the prepare render-only", mode)
		}
	}

	none := scriptgen.GenerateRequest{
		Title:    "Titolo",
		Delivery: scriptgen.DeliverySpec{Drive: scriptgen.DriveDeliveryNone},
	}
	none.Render.DriveFolderID = "job-folder-1"
	if finalJobDriveDeliveryRequested(none) {
		t.Fatal("delivery.drive=none must not ask the Master to deliver anything")
	}
	prepare := scriptgen.FinalJobPrepareV1{RenderOnly: true}
	if err := attachFinalJobDeliveryPlan(&prepare, none, nil, finalJobDriveDeliveryRequested(none), nil); err != nil {
		t.Fatal(err)
	}
	if len(prepare.DeliveryPlan) != 0 {
		t.Fatalf("delivery.drive=none attached a delivery plan: %+v", prepare.DeliveryPlan)
	}
	if !prepare.RenderOnly {
		t.Fatal("delivery.drive=none must leave the prepare render-only")
	}
}

// TestAttachFinalJobWaitsOnlyForWhatTheRunAskedFor pins the two waits apart. The
// Master reports SUCCEEDED while the Drive copy is still uploading: an optional
// run must take the composite and leave, a required run must wait, and an
// optional run that also asked for a channel must wait for that publication
// because it is part of the result the caller requested.
func TestAttachFinalJobWaitsOnlyForWhatTheRunAskedFor(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"job_id":"master-job-1","status":"SUCCEEDED","delivery_status":"RUNNING","artifact_url":"https://master/artifact","artifact_size_bytes":10,"sha256":"` + strings.Repeat("a", 64) + `"}`))
	}))
	defer server.Close()
	client := remotejob.New(server.URL, "test-token")
	client.PollInterval = time.Millisecond
	adapter := &RemoteFinalJobAdapter{client: client, attachBudget: 60 * time.Millisecond}

	optional := scriptgen.GenerateRequest{Delivery: scriptgen.DeliverySpec{Drive: scriptgen.DriveDeliveryOptional}}
	if _, err := adapter.attachFinalJob(context.Background(), "master-job-1", adapter.attachBudget, optional); err != nil {
		t.Fatalf("optional attach waited for the Drive copy: %v", err)
	}

	required := scriptgen.GenerateRequest{Delivery: scriptgen.DeliverySpec{Drive: scriptgen.DriveDeliveryRequired}}
	if _, err := adapter.attachFinalJob(context.Background(), "master-job-1", adapter.attachBudget, required); !errors.Is(err, remotejob.ErrRemotePending) {
		t.Fatalf("required attach = %v, want it to wait for the delivery", err)
	}

	withChannel := optional
	withChannel.PublishingTargets = []scriptgen.PublishingTarget{{DestinationID: "extdst_1", Platform: "youtube"}}
	if _, err := adapter.attachFinalJob(context.Background(), "master-job-1", adapter.attachBudget, withChannel); !errors.Is(err, remotejob.ErrRemotePending) {
		t.Fatalf("optional attach with a channel = %v, want it to wait for the publication", err)
	}
}

// TestFinalJobMasterOwnsCompositeDeliveryOnlyForOptional pins the ONE case where
// this host stops materializing the composite: an optional delivery the plan can
// actually route. Everything else keeps downloading, because either the run
// waits for the upload (required), no copy was asked for (none), or the
// deployment has no destination and this host is the only remaining publisher.
func TestFinalJobMasterOwnsCompositeDeliveryOnlyForOptional(t *testing.T) {
	withFolder := func(mode scriptgen.DriveDeliveryMode) scriptgen.GenerateRequest {
		request := scriptgen.GenerateRequest{Title: "Titolo", Delivery: scriptgen.DeliverySpec{Drive: mode}}
		request.Render.DriveFolderID = "job-folder-1"
		return request
	}

	t.Setenv("VELOX_FINAL_JOB_DRIVE_DESTINATION_ID", "drive-destination-77")
	if !finalJobMasterOwnsCompositeDelivery(withFolder(scriptgen.DriveDeliveryOptional)) {
		t.Fatal("optional delivery with a configured destination must leave the composite on the Master")
	}
	if finalJobMasterOwnsCompositeDelivery(withFolder(scriptgen.DriveDeliveryRequired)) {
		t.Fatal("required delivery must still materialize the composite locally")
	}
	if finalJobMasterOwnsCompositeDelivery(withFolder(scriptgen.DriveDeliveryNone)) {
		t.Fatal("none asks for no copy; the Producer still needs the bytes")
	}

	// No destination configured: the Master has nowhere to deliver, so the
	// Producer keeps the deferred path instead of silently dropping the copy.
	t.Setenv("VELOX_FINAL_JOB_DRIVE_DESTINATION_ID", "")
	if finalJobMasterOwnsCompositeDelivery(withFolder(scriptgen.DriveDeliveryOptional)) {
		t.Fatal("without a destination the Producer must still own the copy")
	}
}
