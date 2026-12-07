package scriptpreflight

// drive_folder_gate.go adapts the local delivery ledger (the stored result
// payloads of finished jobs) to the narrow port POST /api/script/preflight
// consumes for drive_subfolder_name uniqueness.
//
// Why an adapter: the capability must not import a SQLite store, and the store
// must not import the capability. The gate is the only place that knows both
// shapes, exactly like publishing_gate.go.

import (
	"context"

	scriptapi "github.com/Marcuss-ops/PipelineGen/internal/capabilities/script"
	jobstore "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/jobs"
)

// DriveSubfolderClaimReader is the one ledger read the gate needs.
type DriveSubfolderClaimReader interface {
	ClaimedDriveSubfolder(ctx context.Context, name string) (jobstore.DriveSubfolderClaim, bool, error)
}

// scriptDriveSubfolderPreflightGate projects a ledger claim onto the facts the
// preflight reports.
type scriptDriveSubfolderPreflightGate struct {
	reader DriveSubfolderClaimReader
}

// NewScriptDriveSubfolderPreflightGate returns nil when no ledger is wired, so
// the caller leaves the port unset and the route downgrades the uniqueness check
// to a warning instead of a false pass.
func NewScriptDriveSubfolderPreflightGate(reader DriveSubfolderClaimReader) scriptapi.DriveSubfolderPreflightReader {
	if reader == nil {
		return nil
	}
	return scriptDriveSubfolderPreflightGate{reader: reader}
}

func (g scriptDriveSubfolderPreflightGate) ClaimedDriveSubfolder(ctx context.Context, name string) (scriptapi.DriveSubfolderClaim, bool, error) {
	claim, found, err := g.reader.ClaimedDriveSubfolder(ctx, name)
	if err != nil {
		return scriptapi.DriveSubfolderClaim{}, false, err
	}
	if !found {
		return scriptapi.DriveSubfolderClaim{}, false, nil
	}
	return scriptapi.DriveSubfolderClaim{
		JobID:     claim.JobID,
		Status:    claim.Status,
		CreatedAt: claim.CreatedAt,
	}, true, nil
}
