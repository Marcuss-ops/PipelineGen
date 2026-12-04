package script

import (
	"encoding/json"
	"strings"
	"testing"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
)

func TestAttachFinalJobDriveDeliveryPlanUsesOnlyConfiguredDestinationID(t *testing.T) {
	t.Setenv("VELOX_FINAL_JOB_DRIVE_DESTINATION_ID", "drive-destination-77")
	prepare := scriptgen.FinalJobPrepareV1{}
	attachFinalJobDriveDeliveryPlan(&prepare, scriptgen.GenerateRequest{}, nil, true)
	if len(prepare.DeliveryPlan) != 1 || prepare.DeliveryPlan[0].DestinationID != "drive-destination-77" {
		t.Fatalf("delivery plan = %+v", prepare.DeliveryPlan)
	}
	if prepare.DeliveryPlan[0].RetryBudget == nil || *prepare.DeliveryPlan[0].RetryBudget != 3 {
		t.Fatalf("retry budget = %+v, want explicit 3", prepare.DeliveryPlan[0].RetryBudget)
	}
	wire, err := json.Marshal(prepare)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(string(wire)), "token") || strings.Contains(strings.ToLower(string(wire)), "oauth") || strings.Contains(string(wire), "drive-destination-77") == false {
		t.Fatalf("prepare payload contains unexpected credential data or lacks destination ID: %s", wire)
	}
}

// TestAttachFinalJobDriveDeliveryPlanPinsPerJobFolder is the direct-delivery
// routing contract: the Master must publish into the folder and under the name
// this run's own manifest declares, otherwise the direct upload is not
// equivalent to the Producer's publication and the run still needs the double
// hop.
func TestAttachFinalJobDriveDeliveryPlanPinsPerJobFolder(t *testing.T) {
	t.Setenv("VELOX_FINAL_JOB_DRIVE_DESTINATION_ID", "drive-destination-77")
	request := scriptgen.GenerateRequest{PublishFinalVideoToDrive: true, Title: "Titolo"}
	request.Render.DriveFolderID = "job-folder-1"
	result := &scriptgen.GenerateResult{Title: "Titolo / final"}
	prepare := scriptgen.FinalJobPrepareV1{RenderOnly: true}
	attachFinalJobDriveDeliveryPlan(&prepare, request, result, finalJobDriveDeliveryRequested(request))

	if len(prepare.DeliveryPlan) != 1 {
		t.Fatalf("delivery plan = %+v, want one entry", prepare.DeliveryPlan)
	}
	if prepare.RenderOnly {
		t.Fatal("prepare is render-only; the Master would drop the delivery plan")
	}
	entry := prepare.DeliveryPlan[0]
	if entry.FolderID != "job-folder-1" {
		t.Fatalf("folder id = %q, want the render folder", entry.FolderID)
	}
	if entry.Filename != "Titolo - final.mp4" {
		t.Fatalf("filename = %q, want the sanitized certified name", entry.Filename)
	}
	wire, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"folder_id":"job-folder-1"`, `"filename":"Titolo - final.mp4"`} {
		if !strings.Contains(string(wire), want) {
			t.Fatalf("delivery entry %s lacks %s", wire, want)
		}
	}
}

// TestAttachFinalJobDriveDeliveryPlanRequiresAPayloadRequest is the delivery
// contract: the configured destination is WHERE a file would go, never WHY one
// is created. A certification/URL-only run must create no Drive file.
func TestAttachFinalJobDriveDeliveryPlanRequiresAPayloadRequest(t *testing.T) {
	t.Setenv("VELOX_FINAL_JOB_DRIVE_DESTINATION_ID", "drive-destination-77")
	prepare := scriptgen.FinalJobPrepareV1{RenderOnly: true}
	request := scriptgen.GenerateRequest{}
	attachFinalJobDriveDeliveryPlan(&prepare, request, nil, finalJobDriveDeliveryRequested(request))
	if len(prepare.DeliveryPlan) != 0 {
		t.Fatalf("delivery plan = %+v, want unset without a payload request", prepare.DeliveryPlan)
	}
	if !prepare.RenderOnly {
		t.Fatal("prepare without a delivery request must stay render-only")
	}

	request.PublishFinalVideoToDrive = true
	attachFinalJobDriveDeliveryPlan(&prepare, request, nil, finalJobDriveDeliveryRequested(request))
	if len(prepare.DeliveryPlan) != 1 {
		t.Fatalf("delivery plan = %+v, want the explicit opt-in to attach it", prepare.DeliveryPlan)
	}
	if prepare.RenderOnly {
		t.Fatal("prepare with a delivery plan must not be render-only")
	}
}

func TestAttachFinalJobDriveDeliveryPlanRemainsUnsetWithoutDestination(t *testing.T) {
	t.Setenv("VELOX_FINAL_JOB_DRIVE_DESTINATION_ID", "")
	prepare := scriptgen.FinalJobPrepareV1{RenderOnly: true}
	attachFinalJobDriveDeliveryPlan(&prepare, scriptgen.GenerateRequest{}, nil, true)
	if len(prepare.DeliveryPlan) != 0 {
		t.Fatalf("delivery plan = %+v, want unset for compatibility", prepare.DeliveryPlan)
	}
	if !prepare.RenderOnly {
		t.Fatal("prepare without a configured destination must stay render-only")
	}
}
