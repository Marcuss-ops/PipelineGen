package stockpool

// select.go — the ONE fail-closed resolver from a drive_file_id to a catalog
// row. The preflight (single reference and pool), the final-job handoff, the
// t=0 prewarm and the Objectstore resolver all call this function: a second
// first-match or last-row-wins loop is exactly how the same source acquired
// SHA X at submit and SHA Y at FINALIZE.

import (
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
)

// ConflictError is the actionable verdict for an ambiguous catalog: several
// non-canonical rows describe different bytes for one Drive locator. It is a
// typed error so the preflight can refuse the request before any spend instead
// of silently publishing a coin flip.
type ConflictError struct {
	DriveFileID string
	FirstID     string
	FirstSHA    string
	FirstSize   int64
	OtherID     string
	OtherSHA    string
	OtherSize   int64
}

func (e *ConflictError) Error() string {
	if e == nil {
		return "conflicting catalog identities"
	}
	return fmt.Sprintf(
		"Drive file %q resolves to conflicting catalog identities (%s (%s) size %d and %s (%s) size %d); reconcile the drive_file_id rows before publishing",
		e.DriveFileID, e.FirstID, e.FirstSHA, e.FirstSize, e.OtherID, e.OtherSHA, e.OtherSize)
}

// SelectCanonical resolves one Drive locator to one content identity.
//
// Rule, in order:
//  1. rows for another Drive id and nil rows do not compete;
//  2. if any ACTIVE row exists, retired/staging rows do not compete;
//  3. the canonical ingest row (asset id == drive file id) wins outright; a
//     stale non-canonical duplicate is ignored, not treated as ambiguity;
//  4. without a canonical row, certified rows (64-hex SHA) outrank incomplete
//     legacy rows;
//  5. the survivors must agree on (sha256, size): differing identities are a
//     *ConflictError, never an order-dependent choice;
//  6. agreeing survivors tie-break deterministically on AssemblyReady, then on
//     the lexicographically smallest asset id.
//
// An empty result is (nil, nil): the caller decides whether that is "not
// indexed" or a fallback to another lookup.
func SelectCanonical(driveFileID string, assets []*asset.Asset) (*asset.Asset, error) {
	id := strings.TrimSpace(driveFileID)
	if id == "" {
		return nil, nil
	}
	rows := make([]*asset.Asset, 0, len(assets))
	hasActive := false
	for _, candidate := range assets {
		if candidate == nil || strings.TrimSpace(candidate.DriveFileID()) != id {
			continue
		}
		rows = append(rows, candidate)
		if candidate.LifecycleState == asset.StateActive {
			hasActive = true
		}
	}
	if len(rows) == 0 {
		return nil, nil
	}
	if hasActive {
		active := rows[:0]
		for _, row := range rows {
			if row.LifecycleState == "" || row.LifecycleState == asset.StateActive {
				active = append(active, row)
			}
		}
		rows = active
	}

	canonical := make([]*asset.Asset, 0, 1)
	for _, row := range rows {
		if strings.TrimSpace(row.ID) == id {
			canonical = append(canonical, row)
		}
	}
	if len(canonical) > 0 {
		return selectAgreeingIdentity(id, canonical)
	}

	certified := make([]*asset.Asset, 0, len(rows))
	for _, row := range rows {
		if len(strings.TrimSpace(row.BinarySHA256())) == 64 {
			certified = append(certified, row)
		}
	}
	if len(certified) > 0 {
		rows = certified
	}
	return selectAgreeingIdentity(id, rows)
}

// selectAgreeingIdentity returns the deterministic best row, or a
// *ConflictError when the survivors disagree on the bytes they describe.
func selectAgreeingIdentity(driveFileID string, rows []*asset.Asset) (*asset.Asset, error) {
	best := rows[0]
	for _, row := range rows[1:] {
		if betterIdentity(row, best) {
			best = row
		}
	}
	bestSHA := strings.ToLower(strings.TrimSpace(best.BinarySHA256()))
	bestSize := best.SizeBytes()
	for _, other := range rows {
		if other == best {
			continue
		}
		otherSHA := strings.ToLower(strings.TrimSpace(other.BinarySHA256()))
		otherSize := other.SizeBytes()
		if otherSHA == bestSHA && otherSize == bestSize {
			continue
		}
		return nil, &ConflictError{
			DriveFileID: driveFileID,
			FirstID:     best.ID, FirstSHA: bestSHA, FirstSize: bestSize,
			OtherID: other.ID, OtherSHA: otherSHA, OtherSize: otherSize,
		}
	}
	return best, nil
}

// betterIdentity is the deterministic tie-break among rows that describe the
// same bytes: an AssemblyReady row wins, then the lexicographically smallest
// asset id.
func betterIdentity(candidate, prior *asset.Asset) bool {
	candidateReady := Verdict(candidate) == ""
	priorReady := Verdict(prior) == ""
	if candidateReady != priorReady {
		return candidateReady
	}
	return strings.TrimSpace(candidate.ID) < strings.TrimSpace(prior.ID)
}
