package jobs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// DriveSubfolderClaim is the local record of a Drive subfolder name already
// used by a job: the job that used it, its status and when it was created.
type DriveSubfolderClaim struct {
	JobID     string
	Status    string
	CreatedAt string
}

// ClaimedDriveSubfolder reports the most recent job whose stored result payload
// declares this output.render.drive_subfolder_name.
//
// The result payload is where a delivered run records the folder it wrote into,
// so it is the instance's delivery ledger: it answers "has this name already
// been used" without reading Drive. The query is a prefix/suffix match on the
// JSON text because the payload is stored as an opaque document; the window is
// whatever job_results retention keeps, which is the honest bound of a local
// ledger.
func (r *SQLiteStore) ClaimedDriveSubfolder(ctx context.Context, name string) (DriveSubfolderClaim, bool, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return DriveSubfolderClaim{}, false, nil
	}
	pattern := `%"drive_subfolder_name":"` + escapeLikePattern(name) + `"%`
	const query = `
		SELECT j.id, j.status, j.created_at
		  FROM job_results r
		  JOIN jobs j ON j.id = r.job_id
		 WHERE r.result_payload LIKE ? ESCAPE '\'
		 ORDER BY j.created_at DESC
		 LIMIT 1`
	var claim DriveSubfolderClaim
	err := r.db.QueryRowContext(ctx, query, pattern).Scan(&claim.JobID, &claim.Status, &claim.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return DriveSubfolderClaim{}, false, nil
		}
		return DriveSubfolderClaim{}, false, fmt.Errorf("claimed drive subfolder %q: %w", name, err)
	}
	return claim, true, nil
}

// escapeLikePattern neutralizes the LIKE metacharacters so a folder name with an
// underscore (a legal Drive character, a wildcard in SQL) cannot match a
// different folder.
func escapeLikePattern(value string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return replacer.Replace(value)
}
