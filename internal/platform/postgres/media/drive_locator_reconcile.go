// drive_locator_reconcile.go owns the catalog SQL behind the operator-driven
// Drive locator reconciliation. It lives in the canonical media package on
// purpose: cmd/admin must not write media_assets directly, so the detach
// transaction (row lock, re-validation, dual timestamp) executes here.

package media

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// DriveLocatorDetachment is one planned detach: the row whose drive_file_id
// must be cleared, the SHA-256 it was planned against, and the metadata that
// records the provenance.
type DriveLocatorDetachment struct {
	AssetID        string
	ExpectedSHA256 string
	MetadataJSON   string
}

// DetachDriveLocators clears drive_file_id on the planned legacy rows in one
// transaction. Every row is locked and re-verified against the plan before the
// first update, so a concurrent re-index aborts the whole locator instead of
// leaving a half-reconciled catalog. updated_at and updated_at_ts are written
// from the same bind (migration 004).
func DetachDriveLocators(ctx context.Context, db *sql.DB, locator, winnerID, winnerSHA string, legacy []DriveLocatorDetachment, updatedAt string) error {
	if db == nil {
		return fmt.Errorf("detach Drive locators: nil database")
	}
	if strings.TrimSpace(locator) == "" {
		return fmt.Errorf("detach Drive locators: empty locator")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	current, err := loadDriveIdentitySHAsForUpdate(ctx, tx, locator)
	if err != nil {
		return fmt.Errorf("lock catalog rows: %w", err)
	}
	if len(current) != len(legacy)+1 {
		return fmt.Errorf("catalog rows for %s changed while reconciling (expected %d, found %d); transaction aborted", locator, len(legacy)+1, len(current))
	}
	byID := make(map[string]string, len(current))
	for _, row := range current {
		byID[row.id] = row.sha
	}
	lockedWinnerSHA, ok := byID[winnerID]
	if !ok || !strings.EqualFold(strings.TrimSpace(lockedWinnerSHA), strings.TrimSpace(winnerSHA)) {
		return fmt.Errorf("winner %s changed while reconciling %s; transaction aborted", winnerID, locator)
	}
	for _, row := range legacy {
		lockedSHA, ok := byID[row.AssetID]
		if !ok || !strings.EqualFold(strings.TrimSpace(lockedSHA), strings.TrimSpace(row.ExpectedSHA256)) {
			return fmt.Errorf("legacy row %s changed while reconciling %s; transaction aborted", row.AssetID, locator)
		}
	}

	const query = `UPDATE media_assets SET drive_file_id = '', metadata_json = $1, updated_at = $2, updated_at_ts = NULLIF($2, '')::timestamptz WHERE id = $3 AND drive_file_id = $4`
	for _, row := range legacy {
		res, err := tx.ExecContext(ctx, query, row.MetadataJSON, updatedAt, row.AssetID, locator)
		if err != nil {
			return fmt.Errorf("detach asset %s: %w", row.AssetID, err)
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("detach asset %s: %w", row.AssetID, err)
		}
		if affected != 1 {
			return fmt.Errorf("detach asset %s: expected 1 row, updated %d; transaction aborted", row.AssetID, affected)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit reconciliation: %w", err)
	}
	return nil
}

type driveIdentitySHA struct {
	id  string
	sha string
}

// loadDriveIdentitySHAsForUpdate locks every live row bound to the locator and
// returns the identity pair the plan is re-validated against.
func loadDriveIdentitySHAsForUpdate(ctx context.Context, tx *sql.Tx, locator string) ([]driveIdentitySHA, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT id, COALESCE(NULLIF(binary_sha256, ''), NULLIF(content_sha256, ''), '')
		FROM media_assets
		WHERE drive_file_id = $1
		  AND COALESCE(lifecycle_state, '') <> 'DELETED'
		ORDER BY id
		FOR UPDATE`, locator)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []driveIdentitySHA
	for rows.Next() {
		var row driveIdentitySHA
		if err := rows.Scan(&row.id, &row.sha); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
