package script

// remote_final_job_delivery_contract_test.go — the delivery contract decides
// whether the Master is asked to deliver at all. optional and none must leave
// the delivery plan empty: a DestinationID is what keeps SUCCEEDED blocked on
// Drive, so attaching one would silently restore the 18–38 s wait the payload
// just opted out of.

import (
	"testing"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
)

func TestFinalJobDeliveryPlanHonoursTheDeliveryContract(t *testing.T) {
	t.Setenv("VELOX_FINAL_JOB_DRIVE_DESTINATION_ID", "drive-destination-77")
	for _, mode := range []scriptgen.DriveDeliveryMode{scriptgen.DriveDeliveryOptional, scriptgen.DriveDeliveryNone} {
		request := scriptgen.GenerateRequest{
			PublishFinalVideoToDrive: true,
			Title:                    "Titolo",
			Delivery:                 scriptgen.DeliverySpec{Drive: mode},
		}
		request.Render.DriveFolderID = "job-folder-1"
		if finalJobDriveDeliveryRequested(request) {
			t.Fatalf("delivery.drive=%q must keep the composite out of the Master's critical path", mode)
		}
		prepare := scriptgen.FinalJobPrepareV1{RenderOnly: true}
		if err := attachFinalJobDeliveryPlan(&prepare, request, nil, finalJobDriveDeliveryRequested(request), nil); err != nil {
			t.Fatal(err)
		}
		if len(prepare.DeliveryPlan) != 0 {
			t.Fatalf("delivery.drive=%q attached a delivery plan: %+v", mode, prepare.DeliveryPlan)
		}
		if !prepare.RenderOnly {
			t.Fatalf("delivery.drive=%q must leave the prepare render-only", mode)
		}
	}

	required := scriptgen.GenerateRequest{PublishFinalVideoToDrive: true, Title: "Titolo"}
	required.Render.DriveFolderID = "job-folder-1"
	if !finalJobDriveDeliveryRequested(required) {
		t.Fatal("the default contract must still deliver through the Master")
	}
	prepare := scriptgen.FinalJobPrepareV1{RenderOnly: true}
	if err := attachFinalJobDeliveryPlan(&prepare, required, nil, finalJobDriveDeliveryRequested(required), nil); err != nil {
		t.Fatal(err)
	}
	if len(prepare.DeliveryPlan) != 1 {
		t.Fatalf("delivery plan = %+v, want the required contract to attach one entry", prepare.DeliveryPlan)
	}
}
