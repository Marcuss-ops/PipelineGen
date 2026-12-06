package script

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/remotejob"
)

func TestAttachFinalJobDriveDeliveryPlanUsesOnlyConfiguredDestinationID(t *testing.T) {
	t.Setenv("VELOX_FINAL_JOB_DRIVE_DESTINATION_ID", "drive-destination-77")
	prepare := scriptgen.FinalJobPrepareV1{}
	if err := attachFinalJobDeliveryPlan(&prepare, scriptgen.GenerateRequest{}, nil, true, nil); err != nil {
		t.Fatal(err)
	}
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
	if err := attachFinalJobDeliveryPlan(&prepare, request, result, finalJobDriveDeliveryRequested(request), nil); err != nil {
		t.Fatal(err)
	}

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
	if err := attachFinalJobDeliveryPlan(&prepare, request, nil, finalJobDriveDeliveryRequested(request), nil); err != nil {
		t.Fatal(err)
	}
	if len(prepare.DeliveryPlan) != 0 {
		t.Fatalf("delivery plan = %+v, want unset without a payload request", prepare.DeliveryPlan)
	}
	if !prepare.RenderOnly {
		t.Fatal("prepare without a delivery request must stay render-only")
	}

	request.PublishFinalVideoToDrive = true
	if err := attachFinalJobDeliveryPlan(&prepare, request, nil, finalJobDriveDeliveryRequested(request), nil); err != nil {
		t.Fatal(err)
	}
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
	if err := attachFinalJobDeliveryPlan(&prepare, scriptgen.GenerateRequest{}, nil, true, nil); err != nil {
		t.Fatal(err)
	}
	if len(prepare.DeliveryPlan) != 0 {
		t.Fatalf("delivery plan = %+v, want unset for compatibility", prepare.DeliveryPlan)
	}
	if !prepare.RenderOnly {
		t.Fatal("prepare without a configured destination must stay render-only")
	}
}

// TestAttachFinalJobDeliveryPlanSocialTargetsCarryMetadata is the multi-channel
// contract: two channels mean two entries over ONE rendering, each with its own
// immutable metadata snapshot and nothing but an opaque destination id.
func TestAttachFinalJobDeliveryPlanSocialTargetsCarryMetadata(t *testing.T) {
	t.Setenv("VELOX_FINAL_JOB_DRIVE_DESTINATION_ID", "")
	request := scriptgen.GenerateRequest{PublicationMetadata: &scriptgen.PublicationMetadata{
		Title:         "La storia di Roma",
		Description:   "Documentario completo",
		PrivacyStatus: "public",
		Tags:          []string{"storia", " roma ", ""},
	}}
	prepare := scriptgen.FinalJobPrepareV1{RenderOnly: true}
	targets := []scriptgen.PublishingTarget{
		{DestinationID: "extdst_storie", ChannelName: "Storie Italiane", Platform: "youtube"},
		{DestinationID: "extdst_documentari", ChannelName: "Documentari Italia", Platform: "youtube"},
	}
	if err := attachFinalJobDeliveryPlan(&prepare, request, nil, false, targets); err != nil {
		t.Fatal(err)
	}
	if prepare.RenderOnly {
		t.Fatal("a published job must not be render-only: the Master would drop the plan")
	}
	if len(prepare.DeliveryPlan) != 2 {
		t.Fatalf("delivery plan = %+v, want one entry per channel", prepare.DeliveryPlan)
	}
	if prepare.DeliveryPlan[0].DestinationID != "extdst_storie" || prepare.DeliveryPlan[1].DestinationID != "extdst_documentari" {
		t.Fatalf("delivery order = %+v, want payload order", prepare.DeliveryPlan)
	}
	for index, entry := range prepare.DeliveryPlan {
		if entry.RetryBudget == nil || *entry.RetryBudget != 3 {
			t.Fatalf("entry %d retry budget = %+v, want explicit 3", index, entry.RetryBudget)
		}
		if got := entry.Metadata["title"]; got != "La storia di Roma" {
			t.Fatalf("entry %d title = %v", index, got)
		}
		if got := entry.Metadata["privacy_status"]; got != "public" {
			t.Fatalf("entry %d privacy_status = %v", index, got)
		}
		tags, ok := entry.Metadata["tags"].([]string)
		if !ok || len(tags) != 2 || tags[1] != "roma" {
			t.Fatalf("entry %d tags = %#v, want trimmed non-empty tags", index, entry.Metadata["tags"])
		}
	}
	// Each entry owns its metadata: mutating one snapshot must not rewrite the
	// other destination's title.
	prepare.DeliveryPlan[0].Metadata["title"] = "mutated"
	if prepare.DeliveryPlan[1].Metadata["title"] != "La storia di Roma" {
		t.Fatal("delivery entries share one metadata map")
	}
	wire, err := json.Marshal(prepare.DeliveryPlan)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(wire), `"metadata":{"description":"Documentario completo","privacy_status":"public","tags":["storia","roma"],"title":"La storia di Roma"}`) {
		t.Fatalf("delivery plan wire shape does not match the Master's metadata field: %s", wire)
	}
	if strings.Contains(string(wire), "extdst_storie") == false {
		t.Fatalf("delivery plan lost the destination id: %s", wire)
	}
}

// TestAttachFinalJobDeliveryPlanMixesDriveAndSocial proves the two destination
// classes coexist in ONE plan: the previous builder replaced the slice, so a
// social attachment would have silently deleted the Drive delivery.
func TestAttachFinalJobDeliveryPlanMixesDriveAndSocial(t *testing.T) {
	t.Setenv("VELOX_FINAL_JOB_DRIVE_DESTINATION_ID", "drive-destination-77")
	request := scriptgen.GenerateRequest{PublishFinalVideoToDrive: true, Title: "La storia di Roma"}
	prepare := scriptgen.FinalJobPrepareV1{RenderOnly: true}
	targets := []scriptgen.PublishingTarget{{DestinationID: "extdst_storie"}}
	if err := attachFinalJobDeliveryPlan(&prepare, request, nil, finalJobDriveDeliveryRequested(request), targets); err != nil {
		t.Fatal(err)
	}
	if len(prepare.DeliveryPlan) != 2 {
		t.Fatalf("delivery plan = %+v, want Drive plus one channel", prepare.DeliveryPlan)
	}
	if prepare.DeliveryPlan[0].DestinationID != "drive-destination-77" {
		t.Fatalf("drive entry = %+v, want it first and at priority 0", prepare.DeliveryPlan[0])
	}
	if prepare.DeliveryPlan[0].Priority != 0 || prepare.DeliveryPlan[1].Priority == 0 {
		t.Fatalf("priorities = %d/%d, want Drive 0 and social after it", prepare.DeliveryPlan[0].Priority, prepare.DeliveryPlan[1].Priority)
	}
	if len(prepare.DeliveryPlan[0].Metadata) != 0 {
		t.Fatalf("drive entry gained social metadata: %+v", prepare.DeliveryPlan[0].Metadata)
	}
	if prepare.DeliveryPlan[1].Metadata["title"] != "La storia di Roma" {
		t.Fatalf("social entry title = %v, want the run title fallback", prepare.DeliveryPlan[1].Metadata["title"])
	}
}

// TestAttachFinalJobDeliveryPlanAppendsToAnExistingPlan pins the additive
// contract: a second caller adds destinations, it never wins by overwriting.
func TestAttachFinalJobDeliveryPlanAppendsToAnExistingPlan(t *testing.T) {
	t.Setenv("VELOX_FINAL_JOB_DRIVE_DESTINATION_ID", "")
	prepare := scriptgen.FinalJobPrepareV1{DeliveryPlan: []scriptgen.FinalJobDeliveryPlanEntryV1{{DestinationID: "extdst_existing"}}}
	if err := attachFinalJobDeliveryPlan(&prepare, scriptgen.GenerateRequest{}, nil, false, []scriptgen.PublishingTarget{{DestinationID: "extdst_new"}}); err != nil {
		t.Fatal(err)
	}
	if len(prepare.DeliveryPlan) != 2 || prepare.DeliveryPlan[0].DestinationID != "extdst_existing" || prepare.DeliveryPlan[1].DestinationID != "extdst_new" {
		t.Fatalf("delivery plan = %+v, want the existing entry preserved", prepare.DeliveryPlan)
	}
}

// TestAttachFinalJobDeliveryPlanRejectsDuplicateDestination covers the case the
// payload validator cannot see: two channel names that resolve to the same
// destination. Delivering twice to one channel is a double publication.
func TestAttachFinalJobDeliveryPlanRejectsDuplicateDestination(t *testing.T) {
	t.Setenv("VELOX_FINAL_JOB_DRIVE_DESTINATION_ID", "")
	prepare := scriptgen.FinalJobPrepareV1{RenderOnly: true}
	targets := []scriptgen.PublishingTarget{{DestinationID: "extdst_same"}, {DestinationID: "extdst_same"}}
	err := attachFinalJobDeliveryPlan(&prepare, scriptgen.GenerateRequest{}, nil, false, targets)
	if err == nil {
		t.Fatalf("delivery plan = %+v, want a duplicate destination to be rejected", prepare.DeliveryPlan)
	}
	if !strings.Contains(err.Error(), "delivered once") {
		t.Fatalf("error = %v, want the duplicate rule", err)
	}
	if len(prepare.DeliveryPlan) != 0 || !prepare.RenderOnly {
		t.Fatalf("rejected plan must leave PREPARE untouched: plan=%+v render_only=%v", prepare.DeliveryPlan, prepare.RenderOnly)
	}
}

// TestAttachFinalJobDeliveryPlanRejectsUnresolvedTarget keeps the boundary
// honest: a target with no destination must fail instead of producing an entry
// the Master cannot route.
func TestAttachFinalJobDeliveryPlanRejectsUnresolvedTarget(t *testing.T) {
	t.Setenv("VELOX_FINAL_JOB_DRIVE_DESTINATION_ID", "")
	prepare := scriptgen.FinalJobPrepareV1{}
	err := attachFinalJobDeliveryPlan(&prepare, scriptgen.GenerateRequest{}, nil, false, []scriptgen.PublishingTarget{{ChannelName: "Storie Italiane"}})
	if err == nil || !strings.Contains(err.Error(), "no destination_id") {
		t.Fatalf("error = %v, want an unresolved target to be rejected", err)
	}
}

// fakePublishingCatalog records the resolution requests and returns canned ids.
type fakePublishingCatalog struct {
	ids   map[string]string
	err   error
	calls []publishingCatalogCall
}

type publishingCatalogCall struct {
	WorkspaceID int64
	Platform    string
	ChannelName string
}

func (f *fakePublishingCatalog) ResolveDestinationID(_ context.Context, workspaceID int64, platform, channelName string) (string, error) {
	f.calls = append(f.calls, publishingCatalogCall{WorkspaceID: workspaceID, Platform: platform, ChannelName: channelName})
	if f.err != nil {
		return "", f.err
	}
	return f.ids[channelName], nil
}

func TestResolvePublishingTargetsUsesExplicitDestinationWithoutCatalog(t *testing.T) {
	adapter := &RemoteFinalJobAdapter{}
	targets, err := adapter.resolvePublishingTargets(context.Background(), scriptgen.GenerateRequest{PublishingTargets: []scriptgen.PublishingTarget{
		{DestinationID: " extdst_explicit ", WorkspaceID: 5, ChannelName: "Storie Italiane"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 1 || targets[0].DestinationID != "extdst_explicit" {
		t.Fatalf("targets = %+v, want the trimmed explicit destination", targets)
	}
}

func TestResolvePublishingTargetsResolvesChannelNameThroughCatalog(t *testing.T) {
	catalog := &fakePublishingCatalog{ids: map[string]string{"Storie Italiane": "extdst_storie"}}
	adapter := &RemoteFinalJobAdapter{publishingCatalog: catalog}
	targets, err := adapter.resolvePublishingTargets(context.Background(), scriptgen.GenerateRequest{PublishingTargets: []scriptgen.PublishingTarget{
		{WorkspaceID: 5, Platform: "youtube", ChannelName: "Storie Italiane"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 1 || targets[0].DestinationID != "extdst_storie" {
		t.Fatalf("targets = %+v, want the resolved destination", targets)
	}
	if len(catalog.calls) != 1 || catalog.calls[0] != (publishingCatalogCall{WorkspaceID: 5, Platform: "youtube", ChannelName: "Storie Italiane"}) {
		t.Fatalf("catalog calls = %+v", catalog.calls)
	}
}

func TestResolvePublishingTargetsFailsClosed(t *testing.T) {
	named := scriptgen.GenerateRequest{PublishingTargets: []scriptgen.PublishingTarget{{WorkspaceID: 5, ChannelName: "Storie Italiane"}}}
	if _, err := (&RemoteFinalJobAdapter{}).resolvePublishingTargets(context.Background(), named); err == nil {
		t.Fatal("a named target without a catalog must fail instead of dropping the publication")
	}
	withoutWorkspace := scriptgen.GenerateRequest{PublishingTargets: []scriptgen.PublishingTarget{{ChannelName: "Storie Italiane"}}}
	if _, err := (&RemoteFinalJobAdapter{publishingCatalog: &fakePublishingCatalog{}}).resolvePublishingTargets(context.Background(), withoutWorkspace); err == nil {
		t.Fatal("a named target without a workspace must fail")
	}
	failing := &RemoteFinalJobAdapter{publishingCatalog: &fakePublishingCatalog{err: errors.New("catalog down")}}
	_, err := failing.resolvePublishingTargets(context.Background(), named)
	if err == nil || !strings.Contains(err.Error(), "catalog down") {
		t.Fatalf("error = %v, want the catalog failure to surface", err)
	}
}

// The aggregate is the first thing a caller reads after a run, so every
// combination has a name: all published, some published, none and failed, and
// still in flight.
func TestFinalJobPublicationStatus(t *testing.T) {
	cases := map[string]struct {
		statuses []string
		want     string
	}{
		"none":             {nil, ""},
		"all published":    {[]string{"SUCCEEDED", "SUCCEEDED"}, "published"},
		"partially":        {[]string{"SUCCEEDED", "BLOCKED_AUTH"}, "partially_published"},
		"all failed":       {[]string{"FAILED", "BLOCKED_AUTH"}, "failed"},
		"in flight":        {[]string{"PENDING", "RUNNING"}, "pending"},
		"mixed in flight":  {[]string{"SUCCEEDED", "RUNNING"}, "partially_published"},
		"cancelled counts": {[]string{"CANCELLED"}, "failed"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			deliveries := make([]scriptgen.RemoteFinalJobDelivery, 0, len(tc.statuses))
			for _, status := range tc.statuses {
				deliveries = append(deliveries, scriptgen.RemoteFinalJobDelivery{DestinationID: "extdst", Status: status})
			}
			if got := finalJobPublicationStatus(deliveries); got != tc.want {
				t.Fatalf("status = %q, want %q", got, tc.want)
			}
		})
	}
}

// The receipt is what survives the run: a published channel keeps its platform
// URL, a blocked one keeps the reason, and both are reported together.
func TestFinalJobResultCarriesDeliveriesPerDestination(t *testing.T) {
	receipt := finalJobResult("master-1", remotejob.Result{
		Status: "SUCCEEDED",
		Deliveries: []remotejob.Delivery{
			{DestinationID: " extdst_storie ", Status: "succeeded", RemoteID: "yt_a", RemoteURL: " https://youtu.be/yt_a ", AttemptCount: 1},
			{DestinationID: "extdst_documentari", Status: "blocked_auth", ErrorCode: "blocked_auth", ErrorMessage: "channel disconnected"},
		},
	})
	if len(receipt.Deliveries) != 2 {
		t.Fatalf("deliveries = %+v, want one per destination", receipt.Deliveries)
	}
	if receipt.Deliveries[0].DestinationID != "extdst_storie" || receipt.Deliveries[0].PlatformURL != "https://youtu.be/yt_a" {
		t.Fatalf("published delivery = %+v", receipt.Deliveries[0])
	}
	if receipt.Deliveries[1].Status != "BLOCKED_AUTH" || receipt.Deliveries[1].ErrorCode != "blocked_auth" {
		t.Fatalf("blocked delivery = %+v", receipt.Deliveries[1])
	}
	if receipt.PublicationStatus != "partially_published" {
		t.Fatalf("publication status = %q, want partially_published", receipt.PublicationStatus)
	}
}

func TestFinalJobResultWithoutDeliveriesStaysCompatible(t *testing.T) {
	receipt := finalJobResult("master-1", remotejob.Result{Status: "SUCCEEDED", DeliveryStatus: "SUCCEEDED", DriveFileID: "drive-1"})
	if receipt.Deliveries != nil || receipt.PublicationStatus != "" {
		t.Fatalf("receipt = %+v, want no per-destination claims from an older Master", receipt)
	}
	if receipt.DeliveryStatus != "SUCCEEDED" || receipt.DriveFileID != "drive-1" {
		t.Fatalf("legacy delivery fields lost: %+v", receipt)
	}
}

func TestResolvePublishingTargetsWithoutTargetsIsANoop(t *testing.T) {
	targets, err := (&RemoteFinalJobAdapter{}).resolvePublishingTargets(context.Background(), scriptgen.GenerateRequest{})
	if err != nil || targets != nil {
		t.Fatalf("targets = %+v err = %v, want no work without a selection", targets, err)
	}
}
