package scripts

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// EpisodeReconcileReport is the auditable outcome of the legacy episode_id
// backfill. Ambiguous rows are never guessed: they stay without an episode_id
// and remain blocking for the duplicate gate until an operator assigns one with
// recorded proof.
type EpisodeReconcileReport struct {
	Scanned    int                   `json:"scanned"`
	AlreadySet int                   `json:"already_set"`
	Reconciled []int64               `json:"reconciled,omitempty"`
	Ambiguous  []AmbiguousEpisodeRow `json:"ambiguous,omitempty"`
	Applied    bool                  `json:"applied"`
}

// AmbiguousEpisodeRow names one legacy row that cannot be reconciled
// automatically and the reason why.
type AmbiguousEpisodeRow struct {
	ScriptID int64  `json:"script_id"`
	Reason   string `json:"reason"`
}

type runEpisodeProof struct {
	RunID          string
	JobID          string
	IdempotencyKey string
	Project        string
	ItemID         string
	EpisodeID      string
	Revision       string
}

// loadRunEpisodeProofs reads the durable run ledger to prove legacy script
// lineage when metadata_json alone is incomplete. A missing run_observability
// table (minimal test schema) is treated as no proofs; malformed rows are
// ignored, never guessed.
func loadRunEpisodeProofs(ctx context.Context, db *sql.DB) (map[string][]runEpisodeProof, error) {
	proofs := map[string][]runEpisodeProof{}
	rows, err := db.QueryContext(ctx, `
		SELECT COALESCE(run_id, ''), COALESCE(job_id, ''), COALESCE(workflow_payload_json, '')
		FROM run_observability
		WHERE json_valid(workflow_payload_json)`)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "no such table") {
			return proofs, nil
		}
		return nil, fmt.Errorf("reconcile episode ids: read runs: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var runID, jobID, payload string
		if err := rows.Scan(&runID, &jobID, &payload); err != nil {
			return nil, fmt.Errorf("reconcile episode ids: scan run: %w", err)
		}
		var parsed struct {
			Request struct {
				IdempotencyKey   string `json:"idempotency_key"`
				Project          string `json:"project"`
				GenerationItemID string `json:"generation_item_id"`
				EpisodeID        string `json:"episode_id"`
				EpisodeRevision  string `json:"episode_revision"`
			} `json:"request"`
		}
		if err := json.Unmarshal([]byte(payload), &parsed); err != nil {
			continue
		}
		key := strings.TrimSpace(parsed.Request.IdempotencyKey)
		if key == "" {
			continue
		}
		project := strings.TrimSpace(parsed.Request.Project)
		itemID := strings.TrimSpace(parsed.Request.GenerationItemID)
		episodeID := strings.TrimSpace(parsed.Request.EpisodeID)
		if episodeID == "" && project != "" && itemID != "" {
			episodeID = scriptpkg.EpisodeID(project, itemID)
		}
		if episodeID == "" {
			continue
		}
		proofs[key] = append(proofs[key], runEpisodeProof{
			RunID: runID, JobID: jobID, IdempotencyKey: key,
			Project: project, ItemID: itemID, EpisodeID: episodeID,
			Revision: scriptpkg.NormalizeEpisodeRevision(parsed.Request.EpisodeRevision),
		})
	}
	if err := rows.Err(); err != nil && err != sql.ErrNoRows {
		return nil, fmt.Errorf("reconcile episode ids: iterate runs: %w", err)
	}
	return proofs, nil
}

// ReconcileScriptEpisodeIDs derives episode_id for legacy rows only when the
// stored lineage proves the episode: metadata_json carries project and
// generation_item_id, or the matching job/run ledger (idempotency key) carries
// exactly one consistent episode identity. With apply=false it only reports
// what would change. Titles and text similarity are never used: two episodes
// can share a title legitimately. Ambiguous rows stay untouched and blocking.
func ReconcileScriptEpisodeIDs(ctx context.Context, db *sql.DB, apply bool) (EpisodeReconcileReport, error) {
	report := EpisodeReconcileReport{Applied: apply}
	if db == nil {
		return report, fmt.Errorf("reconcile episode ids: database is not wired")
	}
	runProofs, err := loadRunEpisodeProofs(ctx, db)
	if err != nil {
		return report, err
	}
	rows, err := db.QueryContext(ctx, `
		SELECT id, COALESCE(episode_id, ''), COALESCE(metadata_json, ''), COALESCE(idempotency_key, '')
		FROM scripts
		WHERE is_deleted = 0
		ORDER BY id`)
	if err != nil {
		return report, fmt.Errorf("reconcile episode ids: query: %w", err)
	}
	defer func() { _ = rows.Close() }()
	type pending struct {
		id        int64
		episodeID string
		revision  string
		metadata  map[string]any
	}
	var updates []pending
	for rows.Next() {
		var id int64
		var episodeID, metadataJSON, scriptKey string
		if err := rows.Scan(&id, &episodeID, &metadataJSON, &scriptKey); err != nil {
			return report, fmt.Errorf("reconcile episode ids: scan: %w", err)
		}
		report.Scanned++
		if strings.TrimSpace(episodeID) != "" {
			report.AlreadySet++
			continue
		}
		metadata := map[string]any{}
		if strings.TrimSpace(metadataJSON) != "" {
			if err := json.Unmarshal([]byte(metadataJSON), &metadata); err != nil {
				report.Ambiguous = append(report.Ambiguous, AmbiguousEpisodeRow{ScriptID: id, Reason: "metadata_json is not valid JSON"})
				continue
			}
		}
		project := metadataString(metadata, "project")
		itemID := metadataString(metadata, "generation_item_id")
		metadataEpisodeID := ""
		if project != "" && itemID != "" {
			metadataEpisodeID = scriptpkg.EpisodeID(project, itemID)
		}
		metadataRevision := metadataString(metadata, "episode_revision")

		keySet := map[string]bool{}
		if key := metadataString(metadata, "idempotency_key"); key != "" {
			keySet[key] = true
		}
		if key := strings.TrimSpace(scriptKey); key != "" {
			keySet[key] = true
		}
		selectedProofs := map[string]runEpisodeProof{}
		for key := range keySet {
			for _, proof := range runProofs[key] {
				selectedProofs[proof.EpisodeID] = proof
			}
		}
		if len(selectedProofs) > 1 {
			report.Ambiguous = append(report.Ambiguous, AmbiguousEpisodeRow{ScriptID: id, Reason: "conflicting episode identities across job/run ledger rows"})
			continue
		}
		var proof *runEpisodeProof
		for _, value := range selectedProofs {
			copyValue := value
			proof = &copyValue
		}
		proofEpisodeID := ""
		proofRevision := ""
		if proof != nil {
			proofEpisodeID = proof.EpisodeID
			proofRevision = scriptpkg.NormalizeEpisodeRevision(proof.Revision)
			if metadataEpisodeID != "" && metadataEpisodeID != proofEpisodeID {
				report.Ambiguous = append(report.Ambiguous, AmbiguousEpisodeRow{ScriptID: id, Reason: "metadata episode identity conflicts with job/run ledger"})
				continue
			}
			if metadataRevision != "" && scriptpkg.NormalizeEpisodeRevision(metadataRevision) != proofRevision {
				report.Ambiguous = append(report.Ambiguous, AmbiguousEpisodeRow{ScriptID: id, Reason: "metadata episode revision conflicts with job/run ledger"})
				continue
			}
		}
		derived := metadataEpisodeID
		source := "metadata"
		if derived == "" && proofEpisodeID != "" {
			derived = proofEpisodeID
			source = "job_run"
		}
		if derived == "" {
			report.Ambiguous = append(report.Ambiguous, AmbiguousEpisodeRow{ScriptID: id, Reason: "missing project or generation_item_id in metadata_json and no matching job/run lineage"})
			continue
		}
		revision := scriptpkg.NormalizeEpisodeRevision(metadataRevision)
		if metadataRevision == "" && proof != nil && proofRevision != "" {
			revision = proofRevision
			if source == "metadata" {
				source = "metadata+job_run"
			}
		}
		if existing := metadataString(metadata, "episode_id"); existing != "" && existing != derived {
			report.Ambiguous = append(report.Ambiguous, AmbiguousEpisodeRow{ScriptID: id, Reason: "metadata episode_id conflicts with derived identity"})
			continue
		}
		report.Reconciled = append(report.Reconciled, id)
		if apply {
			metadata["episode_id"] = derived
			metadata["episode_revision"] = revision
			reconciliation := map[string]any{
				"source":        source,
				"operator":      "reconcile",
				"reconciled_at": time.Now().UTC().Format(time.RFC3339),
			}
			if proof != nil {
				reconciliation["run_id"] = proof.RunID
				reconciliation["job_id"] = proof.JobID
			}
			metadata["episode_reconciliation"] = reconciliation
			updates = append(updates, pending{id: id, episodeID: derived, revision: revision, metadata: metadata})
		}
	}
	if err := rows.Err(); err != nil {
		return report, fmt.Errorf("reconcile episode ids: iterate: %w", err)
	}
	if !apply || len(updates) == 0 {
		return report, nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return report, fmt.Errorf("reconcile episode ids: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, update := range updates {
		encoded, err := json.Marshal(update.metadata)
		if err != nil {
			return report, fmt.Errorf("reconcile episode ids: marshal metadata for %d: %w", update.id, err)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE scripts
			SET episode_id = ?, episode_revision = ?, metadata_json = ?, updated_at = datetime('now')
			WHERE id = ? AND COALESCE(episode_id, '') = ''`,
			update.episodeID, update.revision, string(encoded), update.id); err != nil {
			return report, fmt.Errorf("reconcile episode ids: update %d: %w", update.id, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return report, fmt.Errorf("reconcile episode ids: commit: %w", err)
	}
	return report, nil
}

// AssignScriptEpisodeID manually binds one script row to an episode. The
// operator must supply the proof (job id, operator name, optional reference):
// the assignment is stored in metadata_json so it is auditable later.
func AssignScriptEpisodeID(ctx context.Context, db *sql.DB, scriptID int64, episodeID, jobID, operator, proof string) error {
	if db == nil {
		return fmt.Errorf("assign episode id: database is not wired")
	}
	episodeID = strings.TrimSpace(episodeID)
	jobID = strings.TrimSpace(jobID)
	operator = strings.TrimSpace(operator)
	proof = strings.TrimSpace(proof)
	if scriptID <= 0 || episodeID == "" || jobID == "" || operator == "" {
		return fmt.Errorf("assign episode id: script id, episode id, job id and operator are required")
	}
	var metadataJSON string
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(metadata_json, '') FROM scripts WHERE id = ?`, scriptID).Scan(&metadataJSON); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("assign episode id: script %d not found", scriptID)
		}
		return fmt.Errorf("assign episode id: read script %d: %w", scriptID, err)
	}
	metadata := map[string]any{}
	if strings.TrimSpace(metadataJSON) != "" {
		if err := json.Unmarshal([]byte(metadataJSON), &metadata); err != nil {
			return fmt.Errorf("assign episode id: script %d metadata_json is not valid JSON: %w", scriptID, err)
		}
	}
	metadata["episode_id"] = episodeID
	metadata["episode_assignment"] = map[string]any{
		"job_id":      jobID,
		"script_id":   scriptID,
		"operator":    operator,
		"proof":       proof,
		"assigned_at": time.Now().UTC().Format(time.RFC3339),
	}
	encoded, err := json.Marshal(metadata)
	if err != nil {
		return fmt.Errorf("assign episode id: marshal metadata: %w", err)
	}
	result, err := db.ExecContext(ctx, `
		UPDATE scripts SET episode_id = ?, metadata_json = ?, updated_at = datetime('now')
		WHERE id = ?`, episodeID, string(encoded), scriptID)
	if err != nil {
		return fmt.Errorf("assign episode id: update script %d: %w", scriptID, err)
	}
	if affected, err := result.RowsAffected(); err == nil && affected == 0 {
		return fmt.Errorf("assign episode id: script %d not found", scriptID)
	}
	return nil
}

func metadataString(metadata map[string]any, key string) string {
	value, ok := metadata[key]
	if !ok {
		return ""
	}
	text, ok := value.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(text)
}
