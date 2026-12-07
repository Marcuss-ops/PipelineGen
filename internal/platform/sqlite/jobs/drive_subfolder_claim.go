package jobs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
)

// DriveSubfolderClaim is the local record of a Drive subfolder name already
// used by a job: the job that used it, its status and when it was created.
type DriveSubfolderClaim struct {
	JobID     string
	Status    string
	CreatedAt string
}

// driveClaimTerminalStatuses are the only statuses in which a job is done
// writing into the folder it declared. Everything else — including a status
// this build does not know — is treated as a live writer.
//
// The store uses the list only to FIND a job still in flight (its payload is the
// only record of a run that has not finished); whether a claim blocks or warns
// is decided by the preflight, which owns the message. The two sides agree by
// construction: both are "the complement of these four", so a new status cannot
// be forgotten on one side. TestClaimedDriveSubfolderSeesTheRunningJob is the
// test that fails when the SQL side stops seeing a live writer.
var driveClaimTerminalStatuses = map[job.Status]bool{
	job.StatusSucceeded:          true,
	job.StatusPartiallySucceeded: true,
	job.StatusFailed:             true,
	job.StatusCancelled:          true,
}

// ClaimedDriveSubfolder reports the job whose payload declares this
// output.render.drive_subfolder_name: an in-flight job first, a delivered one
// otherwise.
//
// Two windows answer two different questions and both are needed:
//
//   - job_payloads is written at submit, so a job that is STILL RUNNING is
//     visible there. r6 started delivering into r5's folder while r5 was at
//     85%; r5 had no job_results row yet, so a ledger that only reads results
//     cannot see the collision that actually happened.
//   - job_results is where a delivered run records the folder it wrote into, so
//     it is the delivery ledger proper: it answers "which delivered file would
//     this run overwrite" for a finished job whose payload retention dropped.
//
// The in-flight claim wins when both exist, because that is the only case in
// which waiting a few minutes removes the problem. The match is on the JSON text
// because the payload is stored as an opaque document; the window is whatever
// payload/result retention keeps, which is the honest bound of a local ledger.
func (r *SQLiteStore) ClaimedDriveSubfolder(ctx context.Context, name string) (DriveSubfolderClaim, bool, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return DriveSubfolderClaim{}, false, nil
	}
	pattern := `%"drive_subfolder_name":"` + escapeLikePattern(name) + `"%`

	claim, found, err := r.claimedDriveSubfolderInFlight(ctx, pattern)
	if err != nil {
		return DriveSubfolderClaim{}, false, err
	}
	if found {
		return claim, true, nil
	}

	const deliveredQuery = `
		SELECT j.id, j.status, j.created_at
		  FROM job_results r
		  JOIN jobs j ON j.id = r.job_id
		 WHERE r.result_payload LIKE ? ESCAPE '\'
		 ORDER BY j.created_at DESC
		 LIMIT 1`
	err = r.db.QueryRowContext(ctx, deliveredQuery, pattern).Scan(&claim.JobID, &claim.Status, &claim.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return DriveSubfolderClaim{}, false, nil
		}
		return DriveSubfolderClaim{}, false, fmt.Errorf("claimed drive subfolder %q: %w", name, err)
	}
	return claim, true, nil
}

// claimedDriveSubfolderInFlight looks for the name in the payloads of jobs that
// have not finished. It is the only query that can see r5 while r5 is still
// running, and it stays cheap because the payloads of live jobs are few.
func (r *SQLiteStore) claimedDriveSubfolderInFlight(ctx context.Context, pattern string) (DriveSubfolderClaim, bool, error) {
	// The terminal list is rendered into the SQL so the query and the preflight
	// predicate cannot disagree about which status means "still writing".
	terminal := make([]string, 0, len(driveClaimTerminalStatuses))
	for status, done := range driveClaimTerminalStatuses {
		if done {
			terminal = append(terminal, string(status))
		}
	}
	sort.Strings(terminal)
	args := make([]any, 0, len(terminal)+1)
	for _, status := range terminal {
		args = append(args, status)
	}
	args = append(args, pattern)
	query := fmt.Sprintf(`
		SELECT j.id, j.status, j.created_at
		  FROM job_payloads p
		  JOIN jobs j ON j.id = p.job_id
		 WHERE j.status NOT IN (%s)
		   AND p.payload LIKE ? ESCAPE '\'
		 ORDER BY j.created_at DESC
		 LIMIT 1`, strings.TrimSuffix(strings.Repeat("?,", len(terminal)), ","))
	var claim DriveSubfolderClaim
	err := r.db.QueryRowContext(ctx, query, args...).Scan(&claim.JobID, &claim.Status, &claim.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return DriveSubfolderClaim{}, false, nil
		}
		return DriveSubfolderClaim{}, false, fmt.Errorf("claimed drive subfolder in flight: %w", err)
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
