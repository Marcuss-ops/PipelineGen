package script

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	_ "github.com/mattn/go-sqlite3"
	"go.uber.org/zap"

	sqljobs "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/jobs"
)

// These tests run the REAL payloads of the 2026-12-06 batch against the REAL
// delivery ledger, through the production preflight handler, opened read-only.
// They are the regression that keeps the gate honest about the operator's
// workflow: a delivered folder is a warning (overwriting it is their call), a
// folder with a live writer is an error.
const (
	productionJobsDB   = "../../../data/jobs/jobs.db.sqlite"
	productionJobsRoot = "../../../ops/jobs"
	// r17b is the successful Al Bano/Romina run; its payload was submitted by
	// an ops script and lives only in the ledger.
	r17bJobID = "job_1796584946542547978_b89578bf"
)

// replayLedgerReader wraps the production store and records the folder names
// the preflight asked about, so a verdict cannot be mistaken for a skipped gate.
type replayLedgerReader struct {
	store *sqljobs.SQLiteStore
	asked []string
}

func (r *replayLedgerReader) ClaimedDriveSubfolder(ctx context.Context, name string) (DriveSubfolderClaim, bool, error) {
	r.asked = append(r.asked, name)
	claim, found, err := r.store.ClaimedDriveSubfolder(ctx, name)
	if err != nil || !found {
		return DriveSubfolderClaim{}, false, err
	}
	return DriveSubfolderClaim{JobID: claim.JobID, Status: claim.Status, CreatedAt: claim.CreatedAt}, true, nil
}

func openProductionLedger(t *testing.T) (*sql.DB, *replayLedgerReader) {
	t.Helper()
	path := filepath.Clean(productionJobsDB)
	if _, err := os.Stat(path); err != nil {
		t.Skipf("production ledger not available: %v", err)
	}
	db, err := sql.Open("sqlite3", "file:"+path+"?mode=ro")
	if err != nil {
		t.Skipf("open ledger read-only: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		t.Skipf("ping ledger: %v", err)
	}
	return db, &replayLedgerReader{store: sqljobs.NewSQLiteStore(db, zap.NewNop())}
}

func postRealPreflight(t *testing.T, reader DriveSubfolderPreflightReader, body string) (*httptest.ResponseRecorder, preflightVerdict) {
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

	var verdict preflightVerdict
	if err := json.Unmarshal(rec.Body.Bytes(), &verdict); err != nil {
		t.Fatalf("response is not a preflight report: %v: %s", err, rec.Body.String())
	}
	return rec, verdict
}

// preflightVerdict keeps only the fields these tests judge.
type preflightVerdict struct {
	OK       bool     `json:"ok"`
	Errors   []string `json:"errors"`
	Warnings []string `json:"warnings"`
}

func (v preflightVerdict) folderError() string {
	return firstContaining(v.Errors, "drive_subfolder_name")
}

func (v preflightVerdict) folderWarning() string {
	return firstContaining(v.Warnings, "drive_subfolder_name")
}

func firstContaining(lines []string, needle string) string {
	for _, line := range lines {
		if strings.Contains(line, needle) {
			return line
		}
	}
	return ""
}

func readProductionPayload(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(productionJobsRoot, name)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("payload %s not available: %v", name, err)
	}
	return string(raw)
}

// TestPreflightRealV30PayloadsPassTheDeliveryFolderGate is the batch that first
// failed this gate: five v30 payloads whose folders belong to SUCCEEDED jobs of
// the same project, from the same day. They are re-runs, not a race, so the gate
// must consult the ledger, find the delivered job, and warn — refusing here
// would turn every iteration of a project into a rename.
func TestPreflightRealV30PayloadsPassTheDeliveryFolderGate(t *testing.T) {
	_, store := openProductionLedger(t)
	payloads := []string{
		"produzioni-20261206/contorno-inchiesta-2026.v30-remy-it-20261206.generate.json",
		"produzioni-20261206/gratteri-saviano-potere.v30-remy-it-20261206.generate.json",
		"produzioni-20261206/gratteri-saviano-racconto-mafie.v30-remy-it-20261206.generate.json",
		"produzioni-20261206/riina-jr-antimafia-potere.v30-remy-it-20261206.generate.json",
		"produzioni-20261206/riina-jr-memoria-familiare.v30-remy-it-20261206.generate.json",
	}
	for _, name := range payloads {
		body := readProductionPayload(t, name)
		folder := driveFolderOf(t, body)
		store.asked = nil
		_, verdict := postRealPreflight(t, store, body)
		if len(store.asked) == 0 {
			t.Fatalf("%s: the gate never consulted the ledger", name)
		}
		if errLine := verdict.folderError(); errLine != "" {
			t.Fatalf("%s: folder %q refused although its claim is terminal: %s", name, folder, errLine)
		}
		warning := verdict.folderWarning()
		if warning == "" {
			t.Fatalf("%s: folder %q passed without warning; an overwrite must still be named", name, folder)
		}
		if !strings.Contains(warning, "job_") {
			t.Fatalf("%s: warning does not name the previous job: %s", name, warning)
		}
		t.Logf("%s: pass with warning: %s", name, warning)
	}
}

// TestPreflightRealFreeFolderPassesQuietly is the pairwise check: the same bytes
// with a folder no job owns must not produce any folder line at all, so the
// warning above cannot be about the payload shape.
func TestPreflightRealFreeFolderPassesQuietly(t *testing.T) {
	_, store := openProductionLedger(t)
	body := readProductionPayload(t, "produzioni-20261206/contorno-inchiesta-2026.v30-remy-it-20261206.generate.json")
	folder := driveFolderOf(t, body)
	renamed := strings.Replace(body, `"drive_subfolder_name": "`+folder+`"`, `"drive_subfolder_name": "`+folder+`-replay-20261207"`, 1)
	if renamed == body {
		renamed = strings.Replace(body, `"drive_subfolder_name":"`+folder+`"`, `"drive_subfolder_name":"`+folder+`-replay-20261207"`, 1)
	}
	if renamed == body {
		t.Fatalf("could not rename the folder in the v30 payload")
	}
	_, verdict := postRealPreflight(t, store, renamed)
	if line := verdict.folderError() + verdict.folderWarning(); line != "" {
		t.Fatalf("a folder no job owns must stay silent, got: %s", line)
	}
}

// TestPreflightRealR17bLedgerPayloadDoesNotDecode pins a separate fact found
// while replaying: the stored payload of the successful r17b run is rejected at
// decode time (400, "items[0].output.audio: is V2-only"), so a historical Albano
// payload cannot be re-preflighted from the ledger at all. The gate runs no
// lookup on a payload that never decodes.
func TestPreflightRealR17bLedgerPayloadDoesNotDecode(t *testing.T) {
	db, store := openProductionLedger(t)
	var body string
	if err := db.QueryRow(`SELECT payload FROM job_payloads WHERE job_id = ? LIMIT 1`, r17bJobID).Scan(&body); err != nil {
		t.Skipf("r17b payload not in the ledger: %v", err)
	}
	rec, _ := postRealPreflight(t, store, body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s, want the 400 recorded for the stored r17b payload", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "V2-only") {
		t.Fatalf("body=%s, want the V2-only rejection", rec.Body.String())
	}
	if len(store.asked) != 0 {
		t.Fatalf("the gate ran on a payload that does not decode: %v", store.asked)
	}
}

// TestPreflightRefusesAFolderHeldByARunningJob is the r5/r6 case end to end: the
// store reads a job that is still running (its payload is the only record, since
// job_results appears at render end) and the handler refuses, because waiting
// for that job is what removes the collision. Paired with the terminal case
// above, this is the whole rule: status decides, not the existence of the name.
func TestPreflightRefusesAFolderHeldByARunningJob(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`
		CREATE TABLE jobs (id TEXT PRIMARY KEY, status TEXT NOT NULL, created_at TEXT NOT NULL);
		CREATE TABLE job_payloads (job_id TEXT PRIMARY KEY, payload TEXT NOT NULL, created_at TEXT NOT NULL);
		CREATE TABLE job_results (id INTEGER PRIMARY KEY AUTOINCREMENT, job_id TEXT NOT NULL, result_payload TEXT NOT NULL, created_at TEXT NOT NULL);
		INSERT INTO jobs (id, status, created_at) VALUES ('job_r5', 'RUNNING', '2026-12-04T10:00:00Z');
		INSERT INTO job_payloads (job_id, payload, created_at) VALUES
			('job_r5', '{"output":{"render":{"drive_subfolder_name":"de-gennaro-r5"}}}', '2026-12-04T10:00:00Z');`); err != nil {
		t.Fatalf("seed: %v", err)
	}
	reader := &replayLedgerReader{store: sqljobs.NewSQLiteStore(db, zap.NewNop())}

	body := `{"version":3,"final_job":true,"items":[{"id":"item-1","language":"it","title":"r5/r6",
		"source":{"type":"text","topic":"r5/r6","source_text":"testo"},"script_params":{"target_words":150},
		"output":{"render":{"enabled":true,"drive_subfolder_name":"de-gennaro-r5"}}}]}`
	rec, verdict := postRealPreflight(t, reader, body)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s, want 422 while the folder has a live writer", rec.Code, rec.Body.String())
	}
	line := verdict.folderError()
	if line == "" {
		t.Fatalf("body=%s, want a drive_subfolder_name error naming job_r5", rec.Body.String())
	}
	if !strings.Contains(line, "job_r5") || !strings.Contains(line, "RUNNING") {
		t.Fatalf("error = %s, want the live writer named with its status", line)
	}
}

func driveFolderOf(t *testing.T, body string) string {
	t.Helper()
	const key = `"drive_subfolder_name"`
	index := strings.Index(body, key)
	if index < 0 {
		t.Fatalf("payload declares no %s", key)
	}
	rest := body[index+len(key):]
	start := strings.Index(rest, `"`)
	if start < 0 {
		t.Fatalf("malformed %s", key)
	}
	rest = rest[start+1:]
	end := strings.Index(rest, `"`)
	if end < 0 {
		t.Fatalf("malformed %s", key)
	}
	return rest[:end]
}
