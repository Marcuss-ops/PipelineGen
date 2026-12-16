package script

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

// CS27-06 follow-up (tickets 50/54): a stock pool is expanded by the remote
// Master with a blind shuffle over the raw Drive folder. The preflight must
// therefore prove that EVERY video file in the folder is resolvable by the
// registry the handoff reads, because one unindexed file is a run that dies in
// PUBLISHING_DOCUMENTS after the render.

// fakePoolFolderReader implements both folder ports: the name check (r12) and
// the pool resolvability check (50/54).
type fakePoolFolderReader struct {
	names   map[string]string
	facts   map[string]StockPoolPreflightFact
	missing map[string]bool
	errs    map[string]error
}

func (f fakePoolFolderReader) PreflightStockFolderName(_ context.Context, folderID string) (string, bool, error) {
	name, ok := f.names[folderID]
	return name, ok, nil
}

func (f fakePoolFolderReader) PreflightStockPool(_ context.Context, folderID string) (StockPoolPreflightFact, bool, error) {
	if err := f.errs[folderID]; err != nil {
		return StockPoolPreflightFact{}, false, err
	}
	if f.missing[folderID] {
		return StockPoolPreflightFact{}, false, nil
	}
	fact, ok := f.facts[folderID]
	return fact, ok, nil
}

func TestScriptPreflightAcceptsMixedStockPoolWithWarning(t *testing.T) {
	folders := fakePoolFolderReader{
		names: map[string]string{"1augiasOnlyFolderId001": "De Gennaro - Gratteri"},
		facts: map[string]StockPoolPreflightFact{
			"1augiasOnlyFolderId001": {
				DriveFiles: 3,
				Certified:  2,
				Unindexed:  []string{"raw-archive.mp4 (1xQUnindexedArchiveFile)"},
			},
		},
	}
	rec := postPreflightTo(t, newPreflightRouterWithStock(t, nil, fakeStockReader{}, folders), preflightR12Payload)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`"ok":true`,
		`"pool_drive_files":3`,
		`"pool_certified":2`,
		"2/3 assets assembly-ready; 1 skipped pending non-destructive normalization",
		"non indicizzati",
		"raw-archive.mp4 (1xQUnindexedArchiveFile)",
		"--normalize-mode=derived",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
}

func TestScriptPreflightAcceptsFullyIndexedStockPool(t *testing.T) {
	folders := fakePoolFolderReader{
		names: map[string]string{"1augiasOnlyFolderId001": "De Gennaro - Gratteri"},
		facts: map[string]StockPoolPreflightFact{
			"1augiasOnlyFolderId001": {DriveFiles: 3, Certified: 3},
		},
	}
	rec := postPreflightTo(t, newPreflightRouterWithStock(t, nil, fakeStockReader{}, folders), preflightR12Payload)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{`"ok":true`, `"pool_drive_files":3`, `"pool_certified":3`} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
	if strings.Contains(body, "non indicizzati") {
		t.Fatalf("fully indexed pool was reported as unindexed: %s", body)
	}
}

func TestScriptPreflightRejectsStockPoolWithoutAnyCertifiedAsset(t *testing.T) {
	folders := fakePoolFolderReader{
		names: map[string]string{"1augiasOnlyFolderId001": "De Gennaro - Gratteri"},
		facts: map[string]StockPoolPreflightFact{
			"1augiasOnlyFolderId001": {DriveFiles: 4, Certified: 0, Unindexed: []string{"a.mp4", "b.mp4", "c.mp4", "d.mp4"}},
		},
	}
	rec := postPreflightTo(t, newPreflightRouterWithStock(t, nil, fakeStockReader{}, folders), preflightR12Payload)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "0 certificati") {
		t.Fatalf("body does not name the empty certified set: %s", rec.Body.String())
	}
}

// Ticket 20: every file can have a catalog row and still be unusable. The
// remote worker refuses a non-canonical bitstream (level 4.1, 2 B-frames,
// foreign avcC) in PUBLISHING_DOCUMENTS, so a pool of indexed-but-not-ready
// files must be refused here, naming the files and the remedy.
func TestScriptPreflightRejectsStockPoolOfNonAssemblyReadyFiles(t *testing.T) {
	folders := fakePoolFolderReader{
		names: map[string]string{"1augiasOnlyFolderId001": "De Gennaro - Gratteri"},
		facts: map[string]StockPoolPreflightFact{
			"1augiasOnlyFolderId001": {
				DriveFiles:       2,
				Certified:        0,
				NotAssemblyReady: []string{"a.mp4 (drive-a): non assembly-ready: level=4.1 (atteso 4.0)", "b.mp4 (drive-b): non assembly-ready: b_frames=2 (atteso 0)"},
			},
		},
	}
	rec := postPreflightTo(t, newPreflightRouterWithStock(t, nil, fakeStockReader{}, folders), preflightR12Payload)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`"ok":false`,
		"non assembly-ready",
		"level=4.1 (atteso 4.0)",
		"b_frames=2 (atteso 0)",
		"ingest-stock-folder --folder-id 1augiasOnlyFolderId001 --normalize-mode=derived",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
}

// Ticket 03: an unverifiable pool is not a green pool. The run that cost 49
// renders had preflight ok=true while the Master bridge could not resolve the
// chosen file, so an outage or a missing reader now refuses the submit.
func TestScriptPreflightRejectsUnverifiableStockPool(t *testing.T) {
	folders := fakePoolFolderReader{
		names: map[string]string{"1augiasOnlyFolderId001": "De Gennaro - Gratteri"},
		errs:  map[string]error{"1augiasOnlyFolderId001": errors.New("drive timeout")},
	}
	rec := postPreflightTo(t, newPreflightRouterWithStock(t, nil, fakeStockReader{}, folders), preflightR12Payload)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{`"ok":false`, "pool stock 1augiasOnlyFolderId001 non verificabile", "drive timeout"} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
}

func TestScriptPreflightRejectsStockPoolWhenReaderIsMissing(t *testing.T) {
	folders := fakePoolFolderReader{
		names:   map[string]string{"1augiasOnlyFolderId001": "De Gennaro - Gratteri"},
		missing: map[string]bool{"1augiasOnlyFolderId001": true},
	}
	rec := postPreflightTo(t, newPreflightRouterWithStock(t, nil, fakeStockReader{}, folders), preflightR12Payload)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "non verificabile") {
		t.Fatalf("body does not name the unverified pool: %s", rec.Body.String())
	}
}
