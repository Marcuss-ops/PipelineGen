package script

// Stock-pool submission gate: the pool is a Drive folder the remote Master
// shuffles blindly, so the Producer can only vouch for it by resolving every
// candidate against the same media registry the handoff reads. Both the
// preflight and the generate path share this verdict (ticket 47: a
// preflight-only gate is bypassable). See tickets 50/54.

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/gin-gonic/gin"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/script/contract"
)

// stockSubmissionErrors is the submit-path half of the stock gate. Ticket 47
// proved that a preflight-only check is bypassable: /generate accepted what
// the preflight refused. A stock source the Master cannot resolve fails the
// final job after the render, so the same verdict is applied here, before the
// job is created.
func (h *HandlerGenerate) stockSubmissionErrors(ctx context.Context, env *scriptpkg.GenerationEnvelopeV2) []string {
	refs := scriptpkg.CollectStockReferences(env)
	if len(refs) == 0 || h.preflightStock == nil {
		return nil
	}
	var problems []string
	for _, check := range h.checkPreflightStock(ctx, refs) {
		for _, problem := range check.Problems {
			problems = append(problems, "stock "+stockCheckLabel(check)+": "+problem)
		}
	}
	return problems
}

// writeStockSubmissionError is the canonical 422 for an unresolvable stock
// source on the submit path.
func writeStockSubmissionError(c *gin.Context, problems []string) {
	c.JSON(http.StatusUnprocessableEntity, gin.H{
		"ok": false,
		"error": gin.H{
			"code":      contract.CodeStockValidation,
			"message":   strings.Join(problems, "; "),
			"stage":     "request.validation",
			"retryable": false,
			"extra":     gin.H{"errors": problems},
		},
	})
}

// stockPoolUnindexedSampleLimit bounds how many file names a 422 repeats. The
// operator needs a representative sample and the count, not a 492-line error
// body.
const stockPoolUnindexedSampleLimit = 5

// checkStockPool resolves the declared pool folder against the catalog before
// the job is submitted. A mixed pool is accepted with a WARNING when at least
// one certified asset exists: the runtime selector only picks rows that pass
// stockpool.Verdict, so the skipped files cannot be chosen by the Master. The
// pool is still a hard PROBLEM when no certified asset exists or the folder
// cannot be verified (ticket 03: unknown selectable set is never a green pool).
func (h *HandlerGenerate) checkStockPool(ctx context.Context, ref scriptpkg.StockReference, check *stockPreflightCheck) {
	reader, ok := h.preflightFolders.(StockPoolPreflightReader)
	if !ok || reader == nil {
		check.Problems = append(check.Problems, "pool stock "+ref.ID+" non verificabile: il lettore Drive del pool non è collegato a questa istanza")
		return
	}
	fact, found, err := reader.PreflightStockPool(ctx, strings.TrimSpace(ref.ID))
	if err != nil {
		check.Problems = append(check.Problems, "pool stock "+ref.ID+" non verificabile: "+err.Error())
		return
	}
	if !found {
		check.Problems = append(check.Problems, "pool stock "+ref.ID+" non verificabile: il registro stock o il lettore Drive ricorsivo non è collegato a questa istanza")
		return
	}
	check.PoolDriveFiles = fact.DriveFiles
	check.PoolCertified = fact.Certified
	// The shuffle may select the shortest certified asset in the folder. A
	// declared window that outlasts it would compile into a plan the Master
	// refuses at PUBLISHING_DOCUMENTS, after voice, render and handoff.
	if problem := stockWindowProblem("pool "+ref.ID, ref.StartMs, ref.EndMs, fact.MinDurationUS); problem != "" {
		check.Problems = append(check.Problems, problem)
	}
	if fact.DriveFiles == 0 {
		check.Problems = append(check.Problems, "la cartella stock "+ref.ID+" non contiene file video: il pool non può fornire alcuna scena")
		return
	}
	if fact.Certified == 0 {
		check.Problems = append(check.Problems, fmt.Sprintf(
			"FOLDER_ONBOARDING_REQUIRED: la cartella stock %s non contiene asset assembly-ready nel catalogo (%d file video, 0 certificati)",
			ref.ID, fact.DriveFiles))
		if len(fact.Unindexed) > 0 {
			check.Problems = append(check.Problems, fmt.Sprintf(
				"%d file video non indicizzati su %d (es. %s%s): il pool shuffle può selezionarli e il final job fallirebbe in PUBLISHING_DOCUMENTS; esegui `bin/admin onboard-folder --folder-id %s --project <project> --report <report.json>` e ripeti il preflight",
				len(fact.Unindexed), fact.DriveFiles, sampleList(fact.Unindexed), sampleTail(fact.Unindexed), ref.ID))
		}
		if len(fact.NotAssemblyReady) > 0 {
			// Ticket 20: the row exists, but the bitstream cannot be packet-copied
			// by the assembler. The remote worker refuses it in PUBLISHING_DOCUMENTS
			// with SOURCE_CERTIFICATION_INCOMPATIBLE after the whole render.
			check.Problems = append(check.Problems, fmt.Sprintf(
				"%d file video indicizzati ma non assembly-ready su %d (es. %s%s): il Master li rifiuterebbe in PUBLISHING_DOCUMENTS; normalizzali e re-indicizza la cartella con `admin ingest-stock-folder --folder-id %s --normalize-mode=derived`",
				len(fact.NotAssemblyReady), fact.DriveFiles, sampleList(fact.NotAssemblyReady), sampleTail(fact.NotAssemblyReady), ref.ID))
		}
		if len(fact.Unindexed) == 0 && len(fact.NotAssemblyReady) == 0 {
			check.Problems = append(check.Problems, "nessun asset certificato o assembly-ready nella cartella stock "+ref.ID)
		}
		return
	}
	skipped := len(fact.Unindexed) + len(fact.NotAssemblyReady)
	if skipped == 0 {
		return
	}
	reasons := make([]string, 0, 2)
	if len(fact.Unindexed) > 0 {
		reasons = append(reasons, fmt.Sprintf("%d non indicizzati (es. %s%s)",
			len(fact.Unindexed), sampleList(fact.Unindexed), sampleTail(fact.Unindexed)))
	}
	if len(fact.NotAssemblyReady) > 0 {
		reasons = append(reasons, fmt.Sprintf("%d non assembly-ready (es. %s%s)",
			len(fact.NotAssemblyReady), sampleList(fact.NotAssemblyReady), sampleTail(fact.NotAssemblyReady)))
	}
	check.Warnings = append(check.Warnings, fmt.Sprintf(
		"STOCK_POOL_PARTIAL: %d/%d assets assembly-ready; %d skipped pending non-destructive normalization (%s) nella cartella %s; i file saltati non verranno selezionati dal pool; per abilitarli esegui `admin ingest-stock-folder --folder-id %s --normalize-mode=derived`",
		fact.Certified, fact.DriveFiles, skipped, strings.Join(reasons, "; "), ref.ID, ref.ID))
}

// sampleList renders at most stockPoolUnindexedSampleLimit entries.
func sampleList(entries []string) string {
	limit := len(entries)
	if limit > stockPoolUnindexedSampleLimit {
		limit = stockPoolUnindexedSampleLimit
	}
	return strings.Join(entries[:limit], ", ")
}

// sampleTail counts the entries left out of sampleList.
func sampleTail(entries []string) string {
	if len(entries) <= stockPoolUnindexedSampleLimit {
		return ""
	}
	return fmt.Sprintf(" e altri %d", len(entries)-stockPoolUnindexedSampleLimit)
}
