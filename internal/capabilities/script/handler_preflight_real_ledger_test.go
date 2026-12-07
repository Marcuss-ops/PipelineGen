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
// delivery ledger, through the production preflight handler.
//
// Why in-process instead of HTTP: the deployed Producer is `a15de0d08`
// (2026-12-07 09:18Z) while the delivery-folder gate landed in `622e0a873`, so
// `submit-and-poll.sh` refuses to preflight a drifted checkout
// ("preflight: drift commit server=a15de0d08 checkout=…"). A verdict from that
// binary would say nothing about this gate, and restarting it is a deploy, not
// a test. The handler, the SQL and the payload bytes here are the production
// ones, opened read-only.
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
	errs  []error
}

func (r *replayLedgerReader) ClaimedDriveSubfolder(ctx context.Context, name string) (DriveSubfolderClaim, bool, error) {
	r.asked = append(r.asked, name)
	claim, found, err := r.store.ClaimedDriveSubfolder(ctx, name)
	if err != nil {
		r.errs = append(r.errs, err)
	}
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

func postRealPreflight(t *testing.T, reader DriveSubfolderPreflightReader, body string) *httptest.ResponseRecorder {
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

func readProductionPayload(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(productionJobsRoot, name)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("payload %s not available: %v", name, err)
	}
	return string(raw)
}

// TestPreflightRealV30PayloadsWarnOnTerminalFolderClaims records the decision
// ticket 12 had to make, measured on the real batch: every v30 payload of
// 2026-12-06 declares a folder that the ledger already attributes to 2–4
// earlier jobs of the SAME project, because "v30" is a re-run of a name that a
// previous attempt used. All five owners are terminal (SUCCEEDED) deliveries,
// so the gate now warns and lets them pass: refusing them turned every
// legitimate iteration of a project into a rename, and the r5/r6 hazard is a
// concurrent writer, which an in-flight claim still blocks.
func TestPreflightRealV30PayloadsWarnOnTerminalFolderClaims(t *testing.T) {
	db, store := openProductionLedger(t)
	payloads := []string{
		"produzioni-20261206/contorno-inchiesta-2026.v30-remy-it-20261206.generate.json",
		"produzioni-20261206/gratteri-saviano-potere.v30-remy-it-20261206.generate.json",
		"produzioni-20261206/gratteri-saviano-racconto-mafie.v30-remy-it-20261206.generate.json",
		"produzioni-20261206/riina-jr-antimafia-potere.v30-remy-it-20261206.generate.json",
		"produzioni-20261206/riina-jr-memoria-familiare.v30-remy-it-20261206.generate.json",
	}
	warned := 0
	for _, name := range payloads {
		body := readProductionPayload(t, name)
		folder := driveFolderOf(t, body)
		store.asked = nil
		rec := postRealPreflight(t, store, body)
		if len(store.asked) == 0 {
			t.Fatalf("%s: the gate never consulted the ledger; a green here would prove nothing", name)
		}
		// The harness has the asset/stock readers unwired, so errors[] is
		// non-empty and ok=false whatever the folder gate says. The verdict
		// under test is the ARRAY the folder message lands in: a terminal claim
		// must warn, never error as a concurrent writer.
		var verdict struct {
			Errors   []string `json:"errors"`
			Warnings []string `json:"warnings"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &verdict); err != nil {
			t.Fatalf("%s: decode preflight report: %v", name, err)
		}
		foundWarning := false
		for _, warning := range verdict.Warnings {
			if strings.Contains(warning, "già stato usato") {
				foundWarning = true
			}
		}
		if !foundWarning {
			t.Fatalf("%s: passed without naming the previous delivery in warnings[]: %s", name, rec.Body.String())
		}
		for _, problem := range verdict.Errors {
			if strings.Contains(problem, "già stato usato") || strings.Contains(problem, "in scrittura") {
				t.Fatalf("%s: a terminal claim was reported as an error: %s", name, problem)
			}
		}
		warned++
		var owner, status string
		if err := db.QueryRow(`SELECT j.id, j.status FROM job_results r JOIN jobs j ON j.id = r.job_id
			WHERE r.result_payload LIKE ? ESCAPE '\' ORDER BY j.created_at DESC LIMIT 1`,
			`%"drive_subfolder_name":"`+folder+`"%`).Scan(&owner, &status); err != nil {
			t.Logf("%s: folder %q already claimed (owner lookup failed: %v)", name, folder, err)
			continue
		}
		t.Logf("%s: folder %q refused; latest claim %s (%s)", name, folder, owner, status)
	}
	if warned == 0 {
		t.Fatalf("expected the batch to hit the gate, measured none")
	}
	t.Logf("gate warned on %d/%d v30 payloads", warned, len(payloads))
}

// TestPreflightRealFreeFolderPassesTheGatePairwise proves the refusal is about
// the ledger claim and not about the payload shape: the same bytes with a folder
// no job owns must not produce a delivery-folder error.
func TestPreflightRealFreeFolderPassesTheGatePairwise(t *testing.T) {
	_, store := openProductionLedger(t)
	body := readProductionPayload(t, "produzioni-20261206/contorno-inchiesta-2026.v30-remy-it-20261206.generate.json")
	folder := driveFolderOf(t, body)
	free := folder + "-replay-20261207"
	renamed := strings.Replace(body, `"drive_subfolder_name": "`+folder+`"`, `"drive_subfolder_name": "`+free+`"`, 1)
	if renamed == body {
		renamed = strings.Replace(body, `"drive_subfolder_name":"`+folder+`"`, `"drive_subfolder_name":"`+free+`"`, 1)
	}
	if renamed == body {
		t.Fatalf("could not rename the folder in the v30 payload")
	}
	rec := postRealPreflight(t, store, renamed)
	if strings.Contains(rec.Body.String(), "già stato usato") {
		t.Fatalf("a folder no job owns must not be refused: %s", rec.Body.String())
	}
	t.Logf("free folder %q: no delivery-folder error (status=%d)", free, rec.Code)
}

// TestPreflightRealR17bLedgerPayloadDoesNotDecode pins a separate fact found
// while replaying: the stored payload of the successful r17b run is rejected at
// decode time (400, "items[0].output.audio: is V2-only"), so no historical
// Albano payload can be re-preflighted from the ledger at all. That is a
// replay/portability gap, not a gate verdict, and it must not be lost inside a
// green/red about folders.
func TestPreflightRealR17bLedgerPayloadDoesNotDecode(t *testing.T) {
	db, store := openProductionLedger(t)
	var body string
	if err := db.QueryRow(`SELECT payload FROM job_payloads WHERE job_id = ? LIMIT 1`, r17bJobID).Scan(&body); err != nil {
		t.Skipf("r17b payload not in the ledger: %v", err)
	}
	rec := postRealPreflight(t, store, body)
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
