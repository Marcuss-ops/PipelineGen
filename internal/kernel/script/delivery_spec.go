package script

import (
	"fmt"
	"strings"
)

// DriveDeliveryMode answers the ONE question the delivery block asks: does the
// finished composite have to exist on Google Drive before the job is done?
//
// It is deliberately separate from the per-artifact publication flags
// (publish_final_video_to_drive, render.drive_folder_id): those say WHERE a
// Drive copy belongs, this says whether the job's terminal state depends on
// that copy existing. The two were conflated before: a certification run that
// wanted no Drive file had to leave the folder and the flag unset, and a run
// that wanted the copy had to wait 18–38 s for it.
type DriveDeliveryMode string

const (
	// DriveDeliveryRequired is the historical contract: the Master delivers the
	// composite to Drive inside the job's critical path and the job does not
	// become SUCCEEDED until Drive confirmed the upload. It is the default when
	// the block is omitted, so every recorded payload replays unchanged.
	DriveDeliveryRequired DriveDeliveryMode = "required"

	// DriveDeliveryOptional keeps the Drive copy best-effort: the run reaches
	// SUCCEEDED as soon as the composite exists, the local artifact manifest
	// marks the publication deferred, and the Producer's own outbox uploads and
	// retries it. The result reports the copy as pending until that happens, and
	// as failed when the outbox gives up.
	DriveDeliveryOptional DriveDeliveryMode = "optional"

	// DriveDeliveryNone asks for no Drive copy at all. It wins over
	// render.drive_folder_id and is rejected together with an explicit
	// publish_final_video_to_drive=true, because the same payload cannot both
	// demand and forbid the same upload.
	DriveDeliveryNone DriveDeliveryMode = "none"
)

// DeliverySpec is the delivery block of one item's output.
type DeliverySpec struct {
	// Drive selects the delivery contract of the final composite. Empty means
	// required; an unknown value fails validation instead of silently becoming
	// one of the three (a typo must not change where the deliverable lands).
	Drive DriveDeliveryMode `json:"drive,omitempty"`
}

// DriveDeliveryModes lists the canonical values in the order they are reported
// to a caller that sent something else.
func DriveDeliveryModes() []DriveDeliveryMode {
	return []DriveDeliveryMode{DriveDeliveryRequired, DriveDeliveryOptional, DriveDeliveryNone}
}

// ParseDriveDeliveryMode validates one raw selector. An empty selector is the
// documented default (required); anything else must name a canonical mode.
func ParseDriveDeliveryMode(raw string) (DriveDeliveryMode, error) {
	value := strings.ToLower(strings.TrimSpace(raw))
	for _, mode := range DriveDeliveryModes() {
		if value == string(mode) {
			return mode, nil
		}
	}
	if value == "" {
		return DriveDeliveryRequired, nil
	}
	names := make([]string, 0, len(DriveDeliveryModes()))
	for _, mode := range DriveDeliveryModes() {
		names = append(names, string(mode))
	}
	return "", fmt.Errorf("delivery.drive %q is unknown (canonical: %s)", raw, strings.Join(names, ", "))
}

// Validate rejects an unknown mode. It is called at the structural boundary so
// a typo fails before a render is paid for.
func (d DeliverySpec) Validate() error {
	_, err := ParseDriveDeliveryMode(string(d.Drive))
	return err
}

// ResolveDrive returns the effective mode. It is only safe AFTER Validate: an
// unknown selector resolves to required instead of reaching the delivery plan,
// and the ingress has already refused it.
func (d DeliverySpec) ResolveDrive() DriveDeliveryMode {
	mode, err := ParseDriveDeliveryMode(string(d.Drive))
	if err != nil {
		return DriveDeliveryRequired
	}
	return mode
}

// DrivesThroughMaster reports whether the Master owns the delivery inside the
// job's critical path. Only the required contract does: optional and none both
// leave the Master with no DestinationID for the composite, which is what makes
// SUCCEEDED independent of Drive.
func (d DeliverySpec) DrivesThroughMaster() bool {
	return d.ResolveDrive() == DriveDeliveryRequired
}
