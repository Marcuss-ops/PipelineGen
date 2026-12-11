// cmd/admin/reconcile_drive_identities.go — reconcile mutable Drive locators.
//
// A Drive file ID is mutable: the file can be replaced in place while the ID
// stays the same. When several catalog rows keep that ID, ResolveByDriveFileID
// has to choose one of them, and a consumer can silently inherit an old
// identity. This command settles the ambiguity by reading the bytes Drive
// serves NOW, hashing them, selecting the one catalog row that matches, and
// detaching the locator from every other verified legacy row.
//
//	admin reconcile-drive-identities            # dry-run: download + plan only
//	admin reconcile-drive-identities --apply    # detach legacy rows, one TX per locator
//
// Why detach instead of setting lifecycle_state=DELETED: job results, project
// payloads and editorial records still reference historical asset IDs. Deleting
// those rows would hide them from every reader. Clearing drive_file_id (and
// recording the old locator in metadata) removes exactly the ambiguous locator
// while keeping the historical asset addressable by ID and preserving its
// drive_link for provenance.
//
// The command fails closed: a locator with no matching row, a Drive error, or a
// row whose metadata is not valid JSON is reported and left untouched. It never
// invents a winner and never marks a row it could not verify against the bytes
// Drive serves.
package drive

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/cli"
	"github.com/Marcuss-ops/PipelineGen/internal/app/wiring"
	platformdrive "github.com/Marcuss-ops/PipelineGen/internal/platform/drive"
	"github.com/Marcuss-ops/PipelineGen/pkg/atomicwrite"
)

// driveReconcileReader is the narrow Drive surface this command needs. It is
// satisfied by root.Drive.Reader and lets the byte-verification path stay
// replaceable in tests.
type driveReconcileReader interface {
	GetFileMeta(ctx context.Context, fileID string) (*platformdrive.FileMeta, error)
	DownloadFile(ctx context.Context, fileID string) (io.ReadCloser, string, error)
}

type driveIdentityRow struct {
	ID             string
	DriveFileID    string
	LifecycleState string
	BinarySHA256   string
	ContentSHA256  string
	LocalPath      string
	MetadataJSON   string
	SortTS         string // updated_at_ts when present, otherwise updated_at
}

// SHA is the byte identity: binary_sha256 is the measured projection, and
// content_sha256 is the canonical fallback for older rows.
func (r driveIdentityRow) SHA() string {
	if v := strings.TrimSpace(r.BinarySHA256); v != "" {
		return v
	}
	return strings.TrimSpace(r.ContentSHA256)
}

func (r driveIdentityRow) SizeBytes() int64 { return assetMetadataSize(r.MetadataJSON) }

func (r driveIdentityRow) isCanonical(locator string) bool {
	return strings.TrimSpace(r.ID) == strings.TrimSpace(locator)
}

type driveReconcileResult struct {
	Locator       string   `json:"locator"`
	Status        string   `json:"status"`
	CurrentSHA    string   `json:"current_sha256,omitempty"`
	CurrentSize   int64    `json:"current_size_bytes,omitempty"`
	Rows          int      `json:"rows"`
	Winner        string   `json:"winner,omitempty"`
	Legacy        []string `json:"legacy,omitempty"`
	EmptyIdentity []string `json:"empty_identity,omitempty"`
	Error         string   `json:"error,omitempty"`
}

type driveReconcileReport struct {
	GeneratedAt string                 `json:"generated_at"`
	Applied     bool                   `json:"applied"`
	Results     []driveReconcileResult `json:"results"`
}

func RunReconcileDriveIdentities(args []string) error {
	fs := flag.NewFlagSet("reconcile-drive-identities", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	apply := fs.Bool("apply", false, "Write the plan: detach drive_file_id from legacy rows in one transaction per locator")
	limit := fs.Int("limit", 0, "Process at most N ambiguous locators (0 = all)")
	locatorFilter := fs.String("locator", "", "Comma-separated Drive file IDs to reconcile (default: every ambiguous locator)")
	reportPath := fs.String("report", "", "Optional path for a JSON report")
	timeout := fs.Duration("timeout", 2*time.Hour, "Overall command timeout")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *limit < 0 {
		return fmt.Errorf("--limit must be >= 0")
	}

	only := map[string]struct{}{}
	for _, id := range strings.Split(*locatorFilter, ",") {
		id = strings.TrimSpace(id)
		if id != "" {
			only[id] = struct{}{}
		}
	}

	cfg, log, cleanup, err := cli.AppLogger()
	if err != nil {
		return err
	}
	defer cleanup()
	root, _, rootCleanup, err := wiring.InitComposition(cfg, log)
	if err != nil {
		return fmt.Errorf("initialize composition: %w", err)
	}
	defer rootCleanup()
	if root == nil || root.MediaPostgres == nil {
		return fmt.Errorf("media PostgreSQL SSOT is required (root.MediaPostgres is nil)")
	}
	if root.Drive == nil || root.Drive.Reader == nil {
		return fmt.Errorf("drive reader is required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	db := root.MediaPostgres
	var databaseName string
	if err := db.QueryRowContext(ctx, `SELECT current_database()`).Scan(&databaseName); err == nil {
		fmt.Printf("Media database: %s\n", databaseName)
	}
	locators, err := listAmbiguousDriveLocators(ctx, db, only, *limit)
	if err != nil {
		return err
	}
	if len(locators) == 0 {
		fmt.Println("No ambiguous Drive locators found.")
		return nil
	}

	hasUpdatedAtTS, err := mediaAssetsHaveUpdatedAtTS(ctx, db)
	if err != nil {
		return fmt.Errorf("inspect media_assets schema: %w", err)
	}

	fmt.Printf("Ambiguous Drive locators: %d (apply=%v)\n", len(locators), *apply)
	results := make([]driveReconcileResult, 0, len(locators))
	for i, locator := range locators {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		result := reconcileOneDriveLocator(ctx, db, root.Drive.Reader, locator, *apply, hasUpdatedAtTS)
		results = append(results, result)
		printDriveReconcileResult(i+1, len(locators), result)
	}

	summary := summarizeDriveReconcileResults(results)
	fmt.Printf("Summary: ready=%d applied=%d already_clean=%d no_match=%d drive_error=%d trashed=%d invalid_metadata=%d apply_error=%d\n",
		summary["ready"], summary["applied"], summary["already_clean"], summary["no_match"],
		summary["drive_error"], summary["trashed"], summary["invalid_metadata"], summary["apply_error"])

	if strings.TrimSpace(*reportPath) != "" {
		report := driveReconcileReport{
			GeneratedAt: time.Now().UTC().Format(time.RFC3339),
			Applied:     *apply,
			Results:     results,
		}
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return fmt.Errorf("marshal report: %w", err)
		}
		if err := atomicwrite.WriteFile(*reportPath, append(data, '\n'), 0o644); err != nil {
			return fmt.Errorf("write report %s: %w", *reportPath, err)
		}
		fmt.Printf("Report: %s\n", *reportPath)
	}

	failed := summary["no_match"] + summary["drive_error"] + summary["trashed"] + summary["invalid_metadata"] + summary["apply_error"]
	if failed > 0 {
		return fmt.Errorf("%d locator(s) were not reconciled; see the report for details", failed)
	}
	return nil
}

// listAmbiguousDriveLocators returns the live Drive IDs bound to more than one
// distinct byte identity. The filter is applied in SQL so a --locator run never
// depends on a caller-provided list being complete.
func listAmbiguousDriveLocators(ctx context.Context, db *sql.DB, only map[string]struct{}, limit int) ([]string, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT drive_file_id
		FROM media_assets
		WHERE drive_file_id IS NOT NULL
		  AND drive_file_id <> ''
		  AND COALESCE(lifecycle_state, '') <> 'DELETED'
		GROUP BY drive_file_id
		HAVING COUNT(DISTINCT COALESCE(NULLIF(binary_sha256, ''), NULLIF(content_sha256, ''), content_sha256)) > 1
		ORDER BY drive_file_id`)
	if err != nil {
		return nil, fmt.Errorf("query ambiguous Drive locators: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan ambiguous Drive locator: %w", err)
		}
		if len(only) > 0 {
			if _, ok := only[id]; !ok {
				continue
			}
		}
		out = append(out, id)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ambiguous Drive locators: %w", err)
	}
	return out, nil
}

func loadDriveIdentityRows(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, locator string, forUpdate bool) ([]driveIdentityRow, error) {
	query := `
		SELECT id,
		       COALESCE(drive_file_id, ''),
		       COALESCE(lifecycle_state, ''),
		       COALESCE(binary_sha256, ''),
		       COALESCE(content_sha256, ''),
		       COALESCE(local_path, ''),
		       COALESCE(metadata_json, ''),
		       COALESCE(updated_at_ts::text, ''),
		       COALESCE(updated_at, '')
		FROM media_assets
		WHERE drive_file_id = $1
		  AND COALESCE(lifecycle_state, '') <> 'DELETED'
		ORDER BY (id = $1) DESC, updated_at DESC, id`
	if forUpdate {
		query += ` FOR UPDATE`
	}
	rows, err := q.QueryContext(ctx, query, locator)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []driveIdentityRow
	for rows.Next() {
		var r driveIdentityRow
		var ts, updated string
		if err := rows.Scan(&r.ID, &r.DriveFileID, &r.LifecycleState, &r.BinarySHA256, &r.ContentSHA256, &r.LocalPath, &r.MetadataJSON, &ts, &updated); err != nil {
			return nil, err
		}
		r.SortTS = ts
		if strings.TrimSpace(r.SortTS) == "" {
			r.SortTS = updated
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func reconcileOneDriveLocator(ctx context.Context, db *sql.DB, reader driveReconcileReader, locator string, apply, hasUpdatedAtTS bool) driveReconcileResult {
	result := driveReconcileResult{Locator: locator}
	rows, err := loadDriveIdentityRows(ctx, db, locator, false)
	if err != nil {
		result.Status = "apply_error"
		result.Error = fmt.Sprintf("load catalog rows: %v", err)
		return result
	}
	result.Rows = len(rows)
	if len(rows) == 0 {
		result.Status = "already_clean"
		return result
	}

	meta, err := reader.GetFileMeta(ctx, locator)
	if err != nil {
		result.Status = "drive_error"
		result.Error = fmt.Sprintf("read Drive metadata: %v", err)
		return result
	}
	if meta == nil || meta.Trashed {
		result.Status = "trashed"
		result.Error = "drive file is missing or trashed"
		return result
	}

	currentSHA, currentSize, err := hashDriveFile(ctx, reader, locator)
	if err != nil {
		result.Status = "drive_error"
		result.Error = fmt.Sprintf("download Drive bytes: %v", err)
		return result
	}
	result.CurrentSHA = currentSHA
	result.CurrentSize = currentSize
	if meta.Size > 0 && meta.Size != currentSize {
		result.Error = fmt.Sprintf("Drive declared %d bytes but served %d", meta.Size, currentSize)
	}

	winner, _ := selectCurrentDriveRow(rows, locator, currentSHA)
	if winner == nil {
		result.Status = "no_match"
		result.Error = fmt.Sprintf("no catalog row matches the %d bytes Drive serves now (sha256=%s)", currentSize, currentSHA)
		return result
	}
	result.Winner = winner.ID

	legacy, unverified := splitLegacyDriveRows(rows, winner.ID)
	result.EmptyIdentity = unverified
	for _, r := range legacy {
		result.Legacy = append(result.Legacy, r.ID)
	}

	if len(legacy) == 0 {
		result.Status = "already_clean"
		return result
	}

	when := time.Now().UTC().Format(time.RFC3339)
	for _, r := range legacy {
		if _, err := markSupersededMetadata(r.MetadataJSON, locator, winner.ID, when); err != nil {
			result.Status = "invalid_metadata"
			result.Error = fmt.Sprintf("asset %s: %v", r.ID, err)
			return result
		}
	}
	if !apply {
		result.Status = "ready"
		return result
	}

	if err := detachLegacyDriveRows(ctx, db, locator, winner, legacy, when, hasUpdatedAtTS); err != nil {
		result.Status = "apply_error"
		result.Error = err.Error()
		return result
	}
	result.Status = "applied"
	return result
}

// selectCurrentDriveRow returns the row whose stored SHA-256 matches the bytes
// Drive serves. When several rows match, the canonical row (id == Drive file
// ID) wins; otherwise the most recently updated row wins. The remaining
// matches are returned so the caller can detach their locator too.
func selectCurrentDriveRow(rows []driveIdentityRow, locator, sha string) (*driveIdentityRow, []driveIdentityRow) {
	sha = strings.TrimSpace(sha)
	if sha == "" {
		return nil, nil
	}
	matches := make([]driveIdentityRow, 0, 1)
	for _, r := range rows {
		if strings.EqualFold(strings.TrimSpace(r.SHA()), sha) {
			matches = append(matches, r)
		}
	}
	if len(matches) == 0 {
		return nil, nil
	}
	sort.SliceStable(matches, func(i, j int) bool {
		ci, cj := matches[i].isCanonical(locator), matches[j].isCanonical(locator)
		if ci != cj {
			return ci
		}
		if matches[i].SortTS != matches[j].SortTS {
			return matches[i].SortTS > matches[j].SortTS
		}
		return matches[i].ID < matches[j].ID
	})
	winner := matches[0]
	return &winner, matches[1:]
}

// splitLegacyDriveRows returns every live row except the verified winner.
// Rows with no SHA are included: they cannot be proven current, so leaving
// their drive_file_id bound would keep ResolveByDriveFileID returning an
// unverified row next to the verified winner. They are also reported separately
// so the operator can see which detaches had no stored identity.
func splitLegacyDriveRows(rows []driveIdentityRow, winnerID string) (legacy []driveIdentityRow, unverified []string) {
	for _, r := range rows {
		if r.ID == winnerID {
			continue
		}
		if strings.TrimSpace(r.SHA()) == "" {
			unverified = append(unverified, r.ID)
		}
		legacy = append(legacy, r)
	}
	sort.Slice(legacy, func(i, j int) bool { return legacy[i].ID < legacy[j].ID })
	return legacy, unverified
}

func hashDriveFile(ctx context.Context, reader driveReconcileReader, fileID string) (string, int64, error) {
	body, _, err := reader.DownloadFile(ctx, fileID)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = body.Close() }()
	h := sha256.New()
	n, err := io.Copy(h, body)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// detachLegacyDriveRows clears drive_file_id on the legacy rows and records the
// superseded locator in metadata. One transaction per locator, with every row
// locked and re-verified against the plan before the first update: a concurrent
// re-index either aborts the whole locator or is left untouched.
func detachLegacyDriveRows(ctx context.Context, db *sql.DB, locator string, winner *driveIdentityRow, legacy []driveIdentityRow, when string, hasUpdatedAtTS bool) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	current, err := loadDriveIdentityRows(ctx, tx, locator, true)
	if err != nil {
		return fmt.Errorf("lock catalog rows: %w", err)
	}
	if len(current) != len(legacy)+1 {
		return fmt.Errorf("catalog rows for %s changed while reconciling (expected %d, found %d); transaction aborted", locator, len(legacy)+1, len(current))
	}
	byID := make(map[string]driveIdentityRow, len(current))
	for _, r := range current {
		byID[r.ID] = r
	}
	lockedWinner, ok := byID[winner.ID]
	if !ok || !strings.EqualFold(strings.TrimSpace(lockedWinner.SHA()), strings.TrimSpace(winner.SHA())) {
		return fmt.Errorf("winner %s changed while reconciling %s; transaction aborted", winner.ID, locator)
	}
	for _, r := range legacy {
		locked, ok := byID[r.ID]
		if !ok || !strings.EqualFold(strings.TrimSpace(locked.SHA()), strings.TrimSpace(r.SHA())) {
			return fmt.Errorf("legacy row %s changed while reconciling %s; transaction aborted", r.ID, locator)
		}
	}

	now := time.Now().UTC().Format(time.RFC3339)
	for _, r := range legacy {
		metadata, err := markSupersededMetadata(r.MetadataJSON, locator, winner.ID, when)
		if err != nil {
			return fmt.Errorf("asset %s: %w", r.ID, err)
		}
		query := `UPDATE media_assets SET drive_file_id = '', metadata_json = $1, updated_at = $2`
		args := []any{metadata, now}
		if hasUpdatedAtTS {
			query += `, updated_at_ts = now()`
		}
		query += ` WHERE id = $3 AND drive_file_id = $4`
		args = append(args, r.ID, locator)
		res, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return fmt.Errorf("detach asset %s: %w", r.ID, err)
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("detach asset %s: %w", r.ID, err)
		}
		if affected != 1 {
			return fmt.Errorf("detach asset %s: expected 1 row, updated %d; transaction aborted", r.ID, affected)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit reconciliation: %w", err)
	}
	return nil
}

// markSupersededMetadata preserves every existing key and adds the provenance
// of the detach. Invalid JSON is refused: rewriting a row we cannot parse would
// destroy editorial metadata.
func markSupersededMetadata(raw, locator, winnerID, when string) (string, error) {
	metadata := map[string]any{}
	if strings.TrimSpace(raw) != "" {
		if err := json.Unmarshal([]byte(raw), &metadata); err != nil {
			return "", fmt.Errorf("metadata_json is not a JSON object: %w", err)
		}
	}
	metadata["superseded_drive_file_id"] = locator
	metadata["superseded_by_asset_id"] = winnerID
	metadata["superseded_at"] = when
	metadata["superseded_reason"] = "drive_identity_reconciliation"
	encoded, err := json.Marshal(metadata)
	if err != nil {
		return "", fmt.Errorf("encode metadata_json: %w", err)
	}
	return string(encoded), nil
}

// assetMetadataSize reads size_bytes (the indexed size) and falls back to
// drive_bytes (the size Drive declared at upload). Both are advisory here: the
// SHA-256 is the identity, size is only used for reporting.
func assetMetadataSize(raw string) int64 {
	if strings.TrimSpace(raw) == "" {
		return 0
	}
	var metadata map[string]any
	if err := json.Unmarshal([]byte(raw), &metadata); err != nil {
		return 0
	}
	for _, key := range []string{"size_bytes", "drive_bytes"} {
		switch value := metadata[key].(type) {
		case float64:
			return int64(value)
		case json.Number:
			if n, err := value.Int64(); err == nil {
				return n
			}
		case string:
			if n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64); err == nil {
				return n
			}
		}
	}
	return 0
}

func mediaAssetsHaveUpdatedAtTS(ctx context.Context, db *sql.DB) (bool, error) {
	var exists bool
	err := db.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema = 'public' AND table_name = 'media_assets' AND column_name = 'updated_at_ts'
		)`).Scan(&exists)
	return exists, err
}

func summarizeDriveReconcileResults(results []driveReconcileResult) map[string]int {
	summary := map[string]int{}
	for _, r := range results {
		summary[r.Status]++
	}
	return summary
}

func printDriveReconcileResult(position, total int, r driveReconcileResult) {
	line := fmt.Sprintf("[%d/%d] %s status=%s rows=%d", position, total, r.Locator, r.Status, r.Rows)
	if r.CurrentSize > 0 || r.CurrentSHA != "" {
		line += fmt.Sprintf(" current_bytes=%d sha256=%s", r.CurrentSize, shortSHA(r.CurrentSHA))
	}
	if r.Winner != "" {
		line += " winner=" + r.Winner
	}
	if len(r.Legacy) > 0 {
		line += fmt.Sprintf(" legacy=%d", len(r.Legacy))
	}
	if len(r.EmptyIdentity) > 0 {
		line += fmt.Sprintf(" empty_identity=%d", len(r.EmptyIdentity))
	}
	if r.Error != "" {
		line += " error=" + r.Error
	}
	fmt.Println(line)
}
