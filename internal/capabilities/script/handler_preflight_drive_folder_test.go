package script

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// fakeDriveSubfolderReader answers one ledger lookup per folder name and records
// the names it was asked about.
type fakeDriveSubfolderReader struct {
	claims map[string]DriveSubfolderClaim
	err    error
	calls  []string
}

func (f *fakeDriveSubfolderReader) ClaimedDriveSubfolder(_ context.Context, name string) (DriveSubfolderClaim, bool, error) {
	f.calls = append(f.calls, name)
	if f.err != nil {
		return DriveSubfolderClaim{}, false, f.err
	}
	claim, ok := f.claims[name]
	return claim, ok, nil
}

func driveFolderPreflightPayload(items ...string) string {
	return `{
  "version": 3,
  "final_job": true,
  "items": [` + strings.Join(items, ",") + `]
}` + "\n"
}

func driveFolderItem(id, folder string) string {
	return `{
    "id": "` + id + `",
    "language": "it",
    "title": "Preflight cartella",
    "source": {"type": "text", "topic": "preflight", "source_text": "testo di prova"},
    "script_params": {"target_words": 150},
    "output": {"render": {"enabled": true, "drive_subfolder_name": "` + folder + `"}}
  }`
}

func postPreflightWithDriveFolders(t *testing.T, reader DriveSubfolderPreflightReader, body string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	h := NewHandlerGenerate(nil, nil, nil, nil, nil)
	h.SetDriveSubfolderPreflight(reader)
	r := gin.New()
	r.POST("/api/script/preflight", h.Preflight)
	req := httptest.NewRequest(http.MethodPost, "/api/script/preflight", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

// r6 started delivering into r5's folder and r5 was deleted at 85%: a claim
// that still has a writer must stop the submit, and the report must name the
// previous job so the operator can see the collision.
func TestScriptPreflightRejectsAnInFlightDriveSubfolderClaim(t *testing.T) {
	reader := &fakeDriveSubfolderReader{claims: map[string]DriveSubfolderClaim{
		"de-gennaro-r5": {JobID: "job_r5", Status: "RUNNING", CreatedAt: "2026-12-04T10:00:00Z"},
	}}
	body := driveFolderPreflightPayload(driveFolderItem("item-1", "de-gennaro-r5"))
	rec := postPreflightWithDriveFolders(t, reader, body)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s, want 422 for an in-flight claim", rec.Code, rec.Body.String())
	}
	for _, want := range []string{`"ok":false`, "in scrittura", "job_r5", "2026-12-04T10:00:00Z"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("body = %s, want %q", rec.Body.String(), want)
		}
	}
	if len(reader.calls) != 1 || reader.calls[0] != "de-gennaro-r5" {
		t.Fatalf("lookups = %v, want the declared folder only", reader.calls)
	}
}

// A terminal claim is a closed delivery, not a concurrent writer. The v30 batch
// showed the difference: every folder it declared belonged to a SUCCEEDED job of
// the same project, so refusing terminal claims turned each re-run into a
// rename. It must warn with the previous job named and let the operator decide.
func TestScriptPreflightWarnsOnATerminalDriveSubfolderClaim(t *testing.T) {
	reader := &fakeDriveSubfolderReader{claims: map[string]DriveSubfolderClaim{
		"de-gennaro-r5": {JobID: "job_r5", Status: "SUCCEEDED", CreatedAt: "2026-12-04T10:00:00Z"},
	}}
	body := driveFolderPreflightPayload(driveFolderItem("item-1", "de-gennaro-r5"))
	rec := postPreflightWithDriveFolders(t, reader, body)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("status=%d body=%s, want a terminal claim to pass with a warning", rec.Code, rec.Body.String())
	}
	for _, want := range []string{"già stato usato", "job_r5", "2026-12-04T10:00:00Z", "sovrascriver"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("body = %s, want %q", rec.Body.String(), want)
		}
	}
	if strings.Contains(rec.Body.String(), "in scrittura") {
		t.Fatalf("body = %s, a terminal claim is not an in-flight writer", rec.Body.String())
	}
}

func TestScriptPreflightAcceptsAFreshDriveSubfolder(t *testing.T) {
	reader := &fakeDriveSubfolderReader{}
	body := driveFolderPreflightPayload(driveFolderItem("item-1", "de-gennaro-r18"))
	rec := postPreflightWithDriveFolders(t, reader, body)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "sottocartella Drive") {
		t.Fatalf("body = %s, want no folder warning for a fresh name", rec.Body.String())
	}
}

// Two items in one payload cannot share a delivery folder: the renderer would
// have both writing into the same child folder whatever the ledger says.
func TestScriptPreflightRejectsDuplicateFoldersInsideOnePayload(t *testing.T) {
	reader := &fakeDriveSubfolderReader{}
	body := driveFolderPreflightPayload(
		driveFolderItem("item-1", "de-gennaro-r18"),
		driveFolderItem("item-2", "de-gennaro-r18"),
	)
	rec := postPreflightWithDriveFolders(t, reader, body)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s, want 422", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "items[0]") {
		t.Fatalf("body = %s, want the first declaration named", rec.Body.String())
	}
	// The duplicate is decided before the ledger: one lookup for the name.
	if len(reader.calls) != 1 {
		t.Fatalf("lookups = %v, want one ledger read for the duplicated name", reader.calls)
	}
}

// An unknown status cannot prove the other writer is done, so it stays
// fail-closed instead of being read as terminal.
func TestScriptPreflightTreatsAnUnknownClaimStatusAsInFlight(t *testing.T) {
	reader := &fakeDriveSubfolderReader{claims: map[string]DriveSubfolderClaim{
		"de-gennaro-r5": {JobID: "job_r5", Status: "", CreatedAt: "2026-12-04T10:00:00Z"},
	}}
	body := driveFolderPreflightPayload(driveFolderItem("item-1", "de-gennaro-r5"))
	rec := postPreflightWithDriveFolders(t, reader, body)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "in scrittura") {
		t.Fatalf("status=%d body=%s, want 422 for a claim with no status", rec.Code, rec.Body.String())
	}
}

// No ledger means the uniqueness is unproven, never proven: a warning keeps the
// route honest without refusing a payload the instance simply cannot audit.
func TestScriptPreflightWarnsWhenTheDriveLedgerIsUnwired(t *testing.T) {
	body := driveFolderPreflightPayload(driveFolderItem("item-1", "de-gennaro-r18"))
	rec := postPreflightWithDriveFolders(t, nil, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	for _, want := range []string{`"ok":true`, "non verificabile", "de-gennaro-r18"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("body = %s, want %q", rec.Body.String(), want)
		}
	}
}

func TestScriptPreflightWarnsWhenTheDriveLedgerFails(t *testing.T) {
	reader := &fakeDriveSubfolderReader{err: fmt.Errorf("ledger unavailable")}
	body := driveFolderPreflightPayload(driveFolderItem("item-1", "de-gennaro-r18"))
	rec := postPreflightWithDriveFolders(t, reader, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s, want a warning, not a refusal", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "lettura del ledger fallita") {
		t.Fatalf("body = %s, want the ledger failure named", rec.Body.String())
	}
}
