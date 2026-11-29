package jobs

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/payloadcap"
	"github.com/Marcuss-ops/PipelineGen/pkg/sqlport"
)

// ErrOverlayDriveParentNotTerminal marks a publication event that arrived
// before its parent job committed a terminal result. This is a scheduling
// condition, not a failed publication.
var ErrOverlayDriveParentNotTerminal = errors.New("overlay Drive parent job is not terminal")

// OverlayDriveLink is the operator-facing receipt written after the durable
// Drive outbox event has completed.
type OverlayDriveLink struct {
	ItemID      string `json:"item_id"`
	Language    string `json:"language"`
	PlanID      string `json:"plan_id,omitempty"`
	DriveFileID string `json:"drive_file_id"`
	DriveLink   string `json:"drive_link"`
	FolderID    string `json:"drive_folder_id,omitempty"`
}

// DriveDelivery is the operator-facing receipt of one deferred Drive
// publication. The outbox consumer writes it after the real upload lands, so
// /full can report delivery from evidence instead of guessing it from the
// render. Only artifacts whose publication was deferred appear here.
type DriveDelivery struct {
	ArtifactID  string `json:"artifact_id,omitempty"`
	Kind        string `json:"kind,omitempty"`
	DriveFileID string `json:"drive_file_id"`
	DriveLink   string `json:"drive_link,omitempty"`
	Status      string `json:"delivery_status"`
}

// OverlayDriveLinkIsCurrent reports whether link belongs to the plan retained
// in the terminal job result. Overlay renders may finish after a failed run
// attempt has already been replaced by a retry; those old publication events
// must not create Drive files or pollute the current result.
func (r *SQLiteStore) OverlayDriveLinkIsCurrent(ctx context.Context, jobID string, link OverlayDriveLink) (bool, error) {
	if r == nil || r.db == nil || strings.TrimSpace(jobID) == "" {
		return false, fmt.Errorf("check overlay Drive link: job id is required")
	}
	var status string
	if err := r.db.QueryRowContext(ctx, `SELECT status FROM jobs WHERE id = ?`, jobID).Scan(&status); err != nil {
		return false, fmt.Errorf("check overlay Drive link: read job status: %w", err)
	}
	if !job.Status(status).IsTerminal() {
		return false, fmt.Errorf("check overlay Drive link: %w: job %s has status %s", ErrOverlayDriveParentNotTerminal, jobID, status)
	}
	var payload string
	if err := r.db.QueryRowContext(ctx, `SELECT result_payload FROM job_results WHERE job_id = ? ORDER BY attempt DESC, id DESC LIMIT 1`, jobID).Scan(&payload); err != nil {
		return false, fmt.Errorf("check overlay Drive link: read job result: %w", err)
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal([]byte(payload), &envelope); err != nil {
		return false, fmt.Errorf("check overlay Drive link: decode job result: %w", err)
	}
	projection := envelope
	if nested := envelope["result"]; len(nested) > 0 {
		var decoded map[string]json.RawMessage
		if err := json.Unmarshal(nested, &decoded); err != nil {
			return false, fmt.Errorf("check overlay Drive link: decode nested result: %w", err)
		}
		if decoded != nil {
			projection = decoded
		}
	}
	if expected := overlayPlanIDForLanguage(projection, link.Language); expected != "" {
		return overlayPlanIDMatches(expected, link.PlanID), nil
	}
	// Older result shapes do not persist plan ids. Keep their existing
	// idempotent publication behavior instead of rejecting valid receipts.
	return true, nil
}

func overlayPlanIDMatches(expected, actual string) bool {
	return strings.TrimSpace(actual) == expected || strings.HasPrefix(strings.TrimSpace(actual), expected+":item:")
}

func overlayPlanIDForLanguage(result map[string]json.RawMessage, language string) string {
	var localized map[string]json.RawMessage
	if err := json.Unmarshal(result["localized_overlay_plans"], &localized); err == nil {
		var plan struct {
			PlanID string `json:"plan_id"`
		}
		if err := json.Unmarshal(localized[language], &plan); err == nil && strings.TrimSpace(plan.PlanID) != "" {
			return strings.TrimSpace(plan.PlanID)
		}
	}
	var plan struct {
		PlanID   string `json:"plan_id"`
		Language string `json:"language"`
	}
	if err := json.Unmarshal(result["overlay_plan"], &plan); err == nil && (plan.Language == "" || plan.Language == language) {
		return strings.TrimSpace(plan.PlanID)
	}
	return ""
}

// RecordOverlayDriveLink merges one completed overlay publication into the
// terminal job result. Outbox handlers can run before the parent job commits;
// returning an error in that case lets the outbox retry instead of writing a
// link that a later job completion would overwrite. Compare-and-swap updates
// preserve links when several overlay events complete concurrently.
func (r *SQLiteStore) RecordOverlayDriveLink(ctx context.Context, jobID string, link OverlayDriveLink) error {
	if r == nil || r.db == nil || strings.TrimSpace(jobID) == "" || strings.TrimSpace(link.ItemID) == "" || strings.TrimSpace(link.DriveLink) == "" {
		return fmt.Errorf("record overlay Drive link: job id, item id and Drive link are required")
	}
	for attempt := 0; attempt < 12; attempt++ {
		// A cancelled context must stop the compare-and-swap loop even when
		// every UPDATE keeps losing the race.
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("record overlay Drive link: %w", err)
		}
		var status string
		if err := r.db.QueryRowContext(ctx, `SELECT status FROM jobs WHERE id = ?`, jobID).Scan(&status); err != nil {
			return fmt.Errorf("record overlay Drive link: read job status: %w", err)
		}
		if !job.Status(status).IsTerminal() {
			return fmt.Errorf("record overlay Drive link: job %s is not terminal (status %s)", jobID, status)
		}
		var rowID int64
		var oldPayload string
		if err := r.db.QueryRowContext(ctx, `SELECT id, result_payload FROM job_results WHERE job_id = ? ORDER BY attempt DESC, id DESC LIMIT 1`, jobID).Scan(&rowID, &oldPayload); err != nil {
			return fmt.Errorf("record overlay Drive link: read job result: %w", err)
		}
		var result map[string]json.RawMessage
		if err := json.Unmarshal([]byte(oldPayload), &result); err != nil {
			return fmt.Errorf("record overlay Drive link: decode job result: %w", err)
		}
		if result == nil {
			return fmt.Errorf("record overlay Drive link: job result is not a JSON object")
		}
		// script.generate stores its rich GenerateResult under the envelope's
		// `result` member; keep the links beside overlay_render there so the
		// status API exposes job.result.result.overlay_links. Other job shapes
		// receive the projection at their root.
		projection := result
		nestedResult := false
		if nested := result["result"]; len(nested) != 0 {
			var decoded map[string]json.RawMessage
			if err := json.Unmarshal(nested, &decoded); err != nil {
				return fmt.Errorf("record overlay Drive link: decode nested result: %w", err)
			}
			if decoded != nil {
				projection = decoded
				nestedResult = true
			}
		}
		var links []OverlayDriveLink
		if raw := projection["overlay_links"]; len(raw) != 0 {
			if err := json.Unmarshal(raw, &links); err != nil {
				return fmt.Errorf("record overlay Drive link: decode existing links: %w", err)
			}
		}
		if expected := overlayPlanIDForLanguage(projection, link.Language); expected != "" {
			if !overlayPlanIDMatches(expected, link.PlanID) {
				// A delayed event from a failed attempt must not be attached to
				// the successful retry's result.
				return nil
			}
			kept := links[:0]
			for _, existing := range links {
				if existing.Language != link.Language || overlayPlanIDMatches(expected, existing.PlanID) {
					kept = append(kept, existing)
				}
			}
			links = kept
		}
		updated := false
		for i := range links {
			if links[i].ItemID == link.ItemID && links[i].Language == link.Language {
				links[i], updated = link, true
				break
			}
		}
		if !updated {
			links = append(links, link)
		}
		sort.Slice(links, func(i, j int) bool {
			if links[i].Language == links[j].Language {
				return links[i].ItemID < links[j].ItemID
			}
			return links[i].Language < links[j].Language
		})
		encodedLinks, err := json.Marshal(links)
		if err != nil {
			return fmt.Errorf("record overlay Drive link: encode links: %w", err)
		}
		projection["overlay_links"] = encodedLinks
		if nestedResult {
			nested, err := json.Marshal(projection)
			if err != nil {
				return fmt.Errorf("record overlay Drive link: encode nested result: %w", err)
			}
			result["result"] = nested
		}
		updatedPayload, err := json.Marshal(result)
		if err != nil {
			return fmt.Errorf("record overlay Drive link: encode result: %w", err)
		}
		res, err := r.db.ExecContext(ctx, `UPDATE job_results SET result_payload = ?, result_hash = ? WHERE id = ? AND result_payload = ?`, string(updatedPayload), digest.SHA256String(string(updatedPayload)), rowID, oldPayload)
		if err != nil {
			return fmt.Errorf("record overlay Drive link: update result: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("record overlay Drive link: inspect update: %w", err)
		}
		if n == 1 {
			return nil
		}
		// Lost the CAS to a concurrent writer: yield briefly, jittered, so the
		// retries are not a busy loop; the ctx check at the top ends it.
		select {
		case <-ctx.Done():
			return fmt.Errorf("record overlay Drive link: %w", ctx.Err())
		case <-time.After(time.Duration(attempt+1) * 3 * time.Millisecond):
		}
	}
	return fmt.Errorf("record overlay Drive link: result for job %s kept changing", jobID)
}

// RecordArtifactDriveDelivery merges a confirmed Drive publication into the
// terminal job result. It is the write half of the rendered/delivered split:
// the run may already be COMPLETED (rendered) while this receipt is still
// pending, and /full must show drive_publication=pending until it exists.
// Compare-and-swap preserves concurrent deliveries of different artifacts.
func (r *SQLiteStore) RecordArtifactDriveDelivery(ctx context.Context, jobID string, delivery DriveDelivery) error {
	if r == nil || r.db == nil || strings.TrimSpace(jobID) == "" ||
		strings.TrimSpace(delivery.ArtifactID) == "" || strings.TrimSpace(delivery.DriveFileID) == "" {
		return fmt.Errorf("record Drive delivery: job id, artifact id and Drive file id are required")
	}
	if strings.TrimSpace(delivery.Status) == "" {
		delivery.Status = "completed"
	}
	for attempt := 0; attempt < 12; attempt++ {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("record Drive delivery: %w", err)
		}
		var status string
		if err := r.db.QueryRowContext(ctx, `SELECT status FROM jobs WHERE id = ?`, jobID).Scan(&status); err != nil {
			return fmt.Errorf("record Drive delivery: read job status: %w", err)
		}
		if !job.Status(status).IsTerminal() {
			return fmt.Errorf("record Drive delivery: job %s is not terminal (status %s)", jobID, status)
		}
		var rowID int64
		var oldPayload string
		if err := r.db.QueryRowContext(ctx, `SELECT id, result_payload FROM job_results WHERE job_id = ? ORDER BY attempt DESC, id DESC LIMIT 1`, jobID).Scan(&rowID, &oldPayload); err != nil {
			return fmt.Errorf("record Drive delivery: read job result: %w", err)
		}
		var result map[string]json.RawMessage
		if err := json.Unmarshal([]byte(oldPayload), &result); err != nil {
			return fmt.Errorf("record Drive delivery: decode job result: %w", err)
		}
		if result == nil {
			return fmt.Errorf("record Drive delivery: job result is not a JSON object")
		}
		projection := result
		nestedResult := false
		if nested := result["result"]; len(nested) != 0 {
			var decoded map[string]json.RawMessage
			if err := json.Unmarshal(nested, &decoded); err != nil {
				return fmt.Errorf("record Drive delivery: decode nested result: %w", err)
			}
			if decoded != nil {
				projection = decoded
				nestedResult = true
			}
		}
		deliveries := map[string]DriveDelivery{}
		if raw := projection["drive_deliveries"]; len(raw) != 0 {
			if err := json.Unmarshal(raw, &deliveries); err != nil {
				return fmt.Errorf("record Drive delivery: decode existing deliveries: %w", err)
			}
			if deliveries == nil {
				deliveries = map[string]DriveDelivery{}
			}
		}
		deliveries[delivery.ArtifactID] = delivery
		encodedDeliveries, err := json.Marshal(deliveries)
		if err != nil {
			return fmt.Errorf("record Drive delivery: encode deliveries: %w", err)
		}
		projection["drive_deliveries"] = encodedDeliveries
		// The top-level projection flips to published from drive_deliveries, but
		// the artifact entry in __artifact_manifest kept saying
		// drive_publication=deferred/drive_file_id=null. Patch the same receipt
		// into the manifest so the two views cannot contradict each other.
		if nestedResult {
			if err := patchArtifactManifestDelivery(projection, delivery); err != nil {
				return err
			}
			nested, err := json.Marshal(projection)
			if err != nil {
				return fmt.Errorf("record Drive delivery: encode nested result: %w", err)
			}
			result["result"] = nested
		}
		if err := patchArtifactManifestDelivery(result, delivery); err != nil {
			return err
		}
		updatedPayload, err := json.Marshal(result)
		if err != nil {
			return fmt.Errorf("record Drive delivery: encode result: %w", err)
		}
		res, err := r.db.ExecContext(ctx, `UPDATE job_results SET result_payload = ?, result_hash = ? WHERE id = ? AND result_payload = ?`, string(updatedPayload), digest.SHA256String(string(updatedPayload)), rowID, oldPayload)
		if err != nil {
			return fmt.Errorf("record Drive delivery: update result: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("record Drive delivery: inspect update: %w", err)
		}
		if n == 1 {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("record Drive delivery: %w", ctx.Err())
		case <-time.After(time.Duration(attempt+1) * 3 * time.Millisecond):
		}
	}
	return fmt.Errorf("record Drive delivery: result for job %s kept changing", jobID)
}

// patchArtifactManifestDelivery rewrites the matching artifact in a result
// scope's __artifact_manifest after a Drive delivery is confirmed. The value
// is stored either as a JSON object or as a JSON-encoded string, so both
// shapes are decoded and re-encoded in their original form. Unknown manifest
// or artifact fields are preserved: this is a surgical receipt merge, not a
// re-serialization through the typed manifest. An absent manifest or an
// artifact that is not in this manifest is a no-op.
func patchArtifactManifestDelivery(scope map[string]json.RawMessage, delivery DriveDelivery) error {
	raw, ok := scope[job.ManifestKey]
	if !ok || len(raw) == 0 {
		return nil
	}
	encodedAsString := false
	manifestJSON := []byte(raw)
	if trimmed := strings.TrimSpace(string(raw)); strings.HasPrefix(trimmed, "\"") {
		var asString string
		if err := json.Unmarshal(raw, &asString); err != nil {
			return fmt.Errorf("record Drive delivery: decode artifact manifest string: %w", err)
		}
		manifestJSON = []byte(asString)
		encodedAsString = true
	}
	var manifest map[string]any
	if err := json.Unmarshal(manifestJSON, &manifest); err != nil {
		return fmt.Errorf("record Drive delivery: decode artifact manifest: %w", err)
	}
	artifacts, ok := manifest["artifacts"].([]any)
	if !ok {
		return nil
	}
	changed := false
	for _, entry := range artifacts {
		artifact, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		id, _ := artifact["id"].(string)
		if strings.TrimSpace(id) != strings.TrimSpace(delivery.ArtifactID) {
			continue
		}
		artifact["drive_file_id"] = delivery.DriveFileID
		if link := strings.TrimSpace(delivery.DriveLink); link != "" {
			artifact["drive_link"] = link
		}
		metadata, _ := artifact["artifact_metadata"].(map[string]any)
		if metadata == nil {
			metadata = map[string]any{}
		}
		metadata["drive_publication"] = "published"
		artifact["artifact_metadata"] = metadata
		changed = true
	}
	if !changed {
		return nil
	}
	updated, err := json.Marshal(manifest)
	if err != nil {
		return fmt.Errorf("record Drive delivery: encode artifact manifest: %w", err)
	}
	if encodedAsString {
		quoted, err := json.Marshal(string(updated))
		if err != nil {
			return fmt.Errorf("record Drive delivery: encode artifact manifest string: %w", err)
		}
		scope[job.ManifestKey] = quoted
		return nil
	}
	scope[job.ManifestKey] = updated
	return nil
}

// persistJobResult is the sole write path for durable job results. The hot
// jobs row intentionally does not carry the result payload; callers invoke
// this with the same transaction as the lifecycle transition.
func persistJobResult(ctx context.Context, tx sqlport.Tx, jobID string, attempt int, payload string) error {
	if tx == nil {
		return fmt.Errorf("persist job result: nil transaction")
	}
	if payload == "" || payload == "null" {
		payload = "{}"
	}
	// DB-04: result_hash identifies the ORIGINAL result (the idempotency
	// contract compares hashes), while the stored blob is bounded. The cap
	// only fires on a pathological payload; a normal result is stored verbatim.
	resultHash := digest.SHA256String(payload)
	storedPayload, _ := payloadcap.EnforceResult(payload)
	_, err := tx.ExecContext(ctx, `
		INSERT INTO job_results (job_id, attempt, result_hash, codec_id, result_payload, created_at)
		VALUES (?, ?, ?, 'json', ?, strftime('%Y-%m-%dT%H:%M:%fZ','now'))
		ON CONFLICT(job_id, attempt, result_hash) DO NOTHING`,
		jobID, attempt, resultHash, storedPayload)
	if err != nil {
		// Legacy/minimal fixtures may predate migration 119. This fallback is
		// intentionally schema-gated; migrated production databases never
		// write the result payload to the hot jobs row.
		if strings.Contains(err.Error(), "no such table: job_results") {
			if _, legacyErr := tx.ExecContext(ctx, `UPDATE jobs SET result_json = ? WHERE id = ?`, payload, jobID); legacyErr == nil {
				return nil
			}
		}
		return fmt.Errorf("persist job result %q: %w", jobID, err)
	}
	return nil
}

func (r *SQLiteStore) hydrateLatestResult(ctx context.Context, j *job.Job) error {
	if r == nil || r.db == nil || j == nil {
		return nil
	}
	var payload string
	err := r.db.QueryRowContext(ctx, `
		SELECT result_payload FROM job_results
		WHERE job_id = ? ORDER BY attempt DESC, id DESC LIMIT 1`, j.ID).Scan(&payload)
	if err == sql.ErrNoRows {
		// Compatibility read for pre-contraction databases. New jobs planes
		// have no result_json column, so the probe is schema-gated.
		if legacy, legacyErr := r.legacyJobJSON(ctx, j.ID, "result_json"); legacyErr == nil && legacy != "" {
			j.Result = []byte(legacy)
		}
		return nil
	}
	if err != nil {
		if strings.Contains(err.Error(), "no such table: job_results") {
			legacy, legacyErr := r.legacyJobJSON(ctx, j.ID, "result_json")
			if legacyErr == nil && legacy != "" {
				j.Result = []byte(legacy)
			}
			return nil
		}
		return err
	}
	j.Result = []byte(payload)
	return nil
}

func persistJobPayload(ctx context.Context, tx sqlport.Tx, jobID string, payload string) error {
	if tx == nil {
		return fmt.Errorf("persist job payload: nil transaction")
	}
	if payload == "" || payload == "null" {
		payload = "{}"
	}
	payloadHash := digest.SHA256String(payload)
	_, err := tx.ExecContext(ctx, `
		INSERT INTO job_payloads (job_id, codec_id, payload, payload_hash, created_at)
		VALUES (?, 'json', ?, ?, strftime('%Y-%m-%dT%H:%M:%fZ','now'))
		ON CONFLICT(job_id) DO UPDATE SET codec_id=excluded.codec_id,
		payload=excluded.payload, payload_hash=excluded.payload_hash`,
		jobID, payload, payloadHash)
	if err != nil {
		if strings.Contains(err.Error(), "no such table: job_payloads") {
			if _, legacyErr := tx.ExecContext(ctx, `UPDATE jobs SET payload_json = ? WHERE id = ?`, payload, jobID); legacyErr == nil {
				return nil
			}
		}
		return fmt.Errorf("persist job payload %q: %w", jobID, err)
	}
	return nil
}

func (r *SQLiteStore) hydrateLatestPayload(ctx context.Context, j *job.Job) error {
	if r == nil || r.db == nil || j == nil {
		return nil
	}
	var payload string
	err := r.db.QueryRowContext(ctx, `SELECT payload FROM job_payloads WHERE job_id = ?`, j.ID).Scan(&payload)
	if err == sql.ErrNoRows {
		if legacy, legacyErr := r.legacyJobJSON(ctx, j.ID, "payload_json"); legacyErr == nil && legacy != "" {
			j.Payload = []byte(legacy)
		}
		return nil
	}
	if err != nil {
		if strings.Contains(err.Error(), "no such table: job_payloads") {
			legacy, legacyErr := r.legacyJobJSON(ctx, j.ID, "payload_json")
			if legacyErr == nil && legacy != "" {
				j.Payload = []byte(legacy)
			}
			return nil
		}
		return err
	}
	j.Payload = []byte(payload)
	return nil
}

// legacyJobJSON reads one retired inline JSON field only when it still exists
// on an older database. Column names are selected from a closed allowlist.
func (r *SQLiteStore) legacyJobJSON(ctx context.Context, jobID, column string) (string, error) {
	if column != "payload_json" && column != "result_json" {
		return "", fmt.Errorf("unsupported legacy jobs column %q", column)
	}
	var value string
	err := r.db.QueryRowContext(ctx, `SELECT `+column+` FROM jobs WHERE id = ?`, jobID).Scan(&value)
	return value, err
}

type rowQueryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func hasJobsColumn(ctx context.Context, q rowQueryer, column string) bool {
	var present int
	err := q.QueryRowContext(ctx,
		`SELECT 1 FROM pragma_table_info('jobs') WHERE name = ? LIMIT 1`, column,
	).Scan(&present)
	return err == nil && present == 1
}

func hasSQLiteTable(ctx context.Context, q rowQueryer, table string) bool {
	var present int
	err := q.QueryRowContext(ctx,
		`SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = ? LIMIT 1`, table,
	).Scan(&present)
	return err == nil && present == 1
}

func (r *SQLiteStore) hydrateJob(ctx context.Context, j *job.Job) error {
	if err := r.hydrateLatestPayload(ctx, j); err != nil {
		return err
	}
	return r.hydrateLatestResult(ctx, j)
}
