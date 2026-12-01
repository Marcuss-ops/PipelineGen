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
	attachFinalJobDriveDeliveryPlan(&prepare)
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

func TestAttachFinalJobDriveDeliveryPlanRemainsUnsetWithoutDestination(t *testing.T) {
	t.Setenv("VELOX_FINAL_JOB_DRIVE_DESTINATION_ID", "")
	prepare := scriptgen.FinalJobPrepareV1{}
	attachFinalJobDriveDeliveryPlan(&prepare)
	if len(prepare.DeliveryPlan) != 0 {
		t.Fatalf("delivery plan = %+v, want unset for compatibility", prepare.DeliveryPlan)
	}
}
