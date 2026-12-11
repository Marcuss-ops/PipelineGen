// Package stockpool owns the ONE selection rule for a Drive stock-pool row.
//
// Preflight, the final-job builder and the t=0 prewarm all resolve the same
// Drive folder, and a difference in row choice means the prewarm warms bytes
// the handoff never asks for (or worse, a SHA the Master rejects). The rule is
// therefore a pure function over the rows returned for one folder:
//
//   - the canonical ingest row (asset id == drive file id) wins;
//   - between rows of the same rank, an AssemblyReady row beats an incomplete
//     one;
//   - two certified rows that disagree on SHA are an ambiguity, not a choice:
//     the caller must skip the asset rather than guess.
package stockpool

import (
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
)

// Resolution is the selected row for one Drive id. Asset is nil when Conflict
// is true: two certified rows disagree on the content identity.
type Resolution struct {
	Asset    *asset.Asset
	Conflict bool
}

// Verdict returns "" when the row can be packet-copied by the remote
// assembler, or the reason it cannot. It is the preflight's canonical verdict;
// the prewarm uses the same function so it never offers an unplayable source.
func Verdict(saved *asset.Asset) string {
	if saved == nil {
		return "nessuna riga di catalogo"
	}
	if strings.TrimSpace(saved.DriveFileID()) == "" {
		return "riga di catalogo senza drive_file_id"
	}
	if saved.LifecycleState != asset.StateActive {
		return "asset non attivo (stato " + string(saved.LifecycleState) + ")"
	}
	if saved.Duration <= 0 {
		return "durata non registrata"
	}
	if len(strings.TrimSpace(saved.ContentHash())) != 64 {
		return "sha256 del contenuto non registrato"
	}
	facts, measured := assemblyready.FromMetadata(saved.GetMetadataString)
	if !measured {
		return "profilo video non misurato: riga indicizzata prima dell'audit del bitstream, re-indicizza il file con index-drive-clip o ingest-stock-folder"
	}
	if strings.TrimSpace(facts.ExtradataSHA256) == "" {
		facts.ExtradataSHA256 = firstNonempty(
			saved.GetMetadataString(assemblyready.MetaVideoExtradataSHA256),
			saved.GetMetadataString(assemblyready.MetaLegacyExtradataSHA256),
		)
	}
	if problems := facts.Deficiencies(); len(problems) > 0 {
		return "non assembly-ready (" + kernelmedia.CanonicalVideoCodecProfile + " " + kernelmedia.CanonicalVideoCodecLevel + "): " + strings.Join(problems, "; ")
	}
	return ""
}

// Prefer reports whether candidate should replace prior for the same Drive id,
// independently of repository row order.
func Prefer(candidate, prior *asset.Asset) bool {
	if candidate == nil {
		return false
	}
	if prior == nil {
		return true
	}
	candidateCanonical := strings.TrimSpace(candidate.ID) == strings.TrimSpace(candidate.DriveFileID())
	priorCanonical := strings.TrimSpace(prior.ID) == strings.TrimSpace(prior.DriveFileID())
	if candidateCanonical != priorCanonical {
		return candidateCanonical
	}
	candidateCertified := Verdict(candidate) == ""
	priorCertified := Verdict(prior) == ""
	return candidateCertified && !priorCertified
}

// SelectCanonicalByDriveID groups the rows by Drive id and applies the SAME
// fail-closed selector as the single-reference callers. A group whose
// surviving rows disagree on content identity is returned as Conflict so the
// caller can skip it instead of prewarming a coin flip.
func SelectCanonicalByDriveID(assets []*asset.Asset) map[string]Resolution {
	groups := make(map[string][]*asset.Asset)
	for _, candidate := range assets {
		if candidate == nil {
			continue
		}
		id := strings.TrimSpace(candidate.DriveFileID())
		if id == "" {
			continue
		}
		groups[id] = append(groups[id], candidate)
	}
	out := make(map[string]Resolution, len(groups))
	for id, rows := range groups {
		selected, err := SelectCanonical(id, rows)
		if err != nil {
			out[id] = Resolution{Conflict: true}
			continue
		}
		if selected == nil {
			continue
		}
		out[id] = Resolution{Asset: selected}
	}
	return out
}

func firstNonempty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
