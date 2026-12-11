package script

// delivery_spec_test.go — `output.delivery.drive` decides whether SUCCEEDED
// means "the MP4 is on Drive" or only "the MP4 exists". It therefore fails
// closed: an unknown selector must never degrade into one of the three modes,
// and a payload cannot demand and forbid the same upload.

import (
	"errors"
	"strings"
	"testing"
)

func deliveryTestEnvelope(delivery DeliverySpec, publishFinalVideo bool) *GenerationEnvelopeV2 {
	return &GenerationEnvelopeV2{
		Version: EnvelopeVersionCanonical,
		Items: []GenerationItemV2{{
			Source:       SourceSpec{Type: "text", Topic: "t"},
			ScriptParams: ScriptSpec{TargetWords: 800},
			Output: OutputSpec{
				Delivery:                 delivery,
				PublishFinalVideoToDrive: publishFinalVideo,
			},
		}},
	}
}

// TestDriveDeliveryDefaultsToRequired is the replay contract: every payload
// recorded before this field existed keeps the historical meaning, so SUCCEEDED
// still implies the composite reached Drive when the run asked for a copy.
func TestDriveDeliveryDefaultsToRequired(t *testing.T) {
	if got := (DeliverySpec{}).ResolveDrive(); got != DriveDeliveryRequired {
		t.Fatalf("empty delivery.drive = %q, want %q", got, DriveDeliveryRequired)
	}
	if !(DeliverySpec{}).WaitsForDriveDelivery() {
		t.Fatal("an omitted delivery block must keep the Master delivery in the critical path")
	}
	if err := deliveryTestEnvelope(DeliverySpec{}, false).Validate(); err != nil {
		t.Fatalf("omitted delivery block must validate: %v", err)
	}
}

// TestParseDriveDeliveryModeTrimsAndFoldsCase keeps the selector forgiving
// about spelling while still refusing values no build implements.
func TestParseDriveDeliveryModeTrimsAndFoldsCase(t *testing.T) {
	for raw, want := range map[string]DriveDeliveryMode{
		" required ": DriveDeliveryRequired,
		"OPTIONAL":   DriveDeliveryOptional,
		" None":      DriveDeliveryNone,
		"":           DriveDeliveryRequired,
	} {
		got, err := ParseDriveDeliveryMode(raw)
		if err != nil {
			t.Fatalf("ParseDriveDeliveryMode(%q): %v", raw, err)
		}
		if got != want {
			t.Fatalf("ParseDriveDeliveryMode(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestParseDriveDeliveryModeRejectsUnknown(t *testing.T) {
	for _, raw := range []string{"always", "async", "SYNC", "deliverable"} {
		if _, err := ParseDriveDeliveryMode(raw); err == nil {
			t.Fatalf("delivery.drive=%q must be rejected", raw)
		} else if !strings.Contains(err.Error(), "canonical: required, optional, none") {
			t.Fatalf("error for %q must name the canonical modes, got %q", raw, err.Error())
		}
	}
}

func TestEnvelopeRejectsUnknownDriveDeliveryMode(t *testing.T) {
	err := deliveryTestEnvelope(DeliverySpec{Drive: "whenever"}, false).Validate()
	var invalid *PlanInvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("Validate error = %v, want PlanInvalidError", err)
	}
	details := strings.Join(invalid.Details, " ")
	if !strings.Contains(details, "output.delivery.drive") || !strings.Contains(details, "whenever") {
		t.Fatalf("details = %v, want the rejected selector named with its output path", invalid.Details)
	}
}

// TestEnvelopeRejectsNoneWithExplicitPublishFlag refuses a payload that both
// forbids the composite's Drive copy and demands it: one of the two spellings
// winning silently is exactly the ambiguity this ticket removes.
func TestEnvelopeRejectsNoneWithExplicitPublishFlag(t *testing.T) {
	err := deliveryTestEnvelope(DeliverySpec{Drive: DriveDeliveryNone}, true).Validate()
	if err == nil {
		t.Fatal("delivery.drive=none with publish_final_video_to_drive=true must be rejected")
	}
	if !strings.Contains(err.Error(), "contradicts") {
		t.Fatalf("error = %q, want the contradiction named", err.Error())
	}
}

// TestDriveDeliveryOwnershipPinsWhoUploadsAndWhoWaits keeps the two questions
// apart, because confusing them is what produced the byte round trip: every
// mode that wants a copy hands it to the Master (so the bytes leave the render
// host once), and only `required` makes the run's terminal state wait for it.
func TestDriveDeliveryOwnershipPinsWhoUploadsAndWhoWaits(t *testing.T) {
	cases := []struct {
		mode  DriveDeliveryMode
		owner bool
		waits bool
	}{
		{DriveDeliveryRequired, true, true},
		{DriveDeliveryOptional, true, false},
		{DriveDeliveryNone, false, false},
	}
	for _, tc := range cases {
		delivery := DeliverySpec{Drive: tc.mode}
		if got := delivery.DeliversThroughMaster(); got != tc.owner {
			t.Fatalf("delivery.drive=%q DeliversThroughMaster() = %v, want %v", tc.mode, got, tc.owner)
		}
		if got := delivery.WaitsForDriveDelivery(); got != tc.waits {
			t.Fatalf("delivery.drive=%q WaitsForDriveDelivery() = %v, want %v", tc.mode, got, tc.waits)
		}
	}
}

func TestEnvelopeAcceptsCanonicalDriveDeliveryModes(t *testing.T) {
	for _, mode := range DriveDeliveryModes() {
		if err := deliveryTestEnvelope(DeliverySpec{Drive: mode}, false).Validate(); err != nil {
			t.Fatalf("delivery.drive=%q must validate: %v", mode, err)
		}
	}
}
