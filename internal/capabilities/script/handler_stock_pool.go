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
			"code":      "STOCK_VALIDATION_FAILED",
			"message":   strings.Join(problems, "; "),
			"stage":     "request.validation",
			"retryable": false,
			"extra":     gin.H{"errors": problems},
		},
	})
}

// stockPoolUnindexedSampleLimit bounds how many unindexed file names a 422
// repeats. The operator needs a representative sample and the count, not a
// 492-line error body.
const stockPoolUnindexedSampleLimit = 5

// checkStockPool resolves the declared pool folder against the catalog before
// the job is submitted. It is deliberately a PROBLEM when any video file is
// uncertified: the Master shuffles the raw folder, so a single unindexed file
// can be selected and the run dies in PUBLISHING_DOCUMENTS after the render
// (tickets 50/54).
//
// Since ticket 03 a pool that cannot be verified is a problem too, not a
// warning: "preflight green, final job red" was exactly the false green that
// cost a 49-scene render, and a pool whose selectable set is unknown is not a
// pool the Producer can vouch for.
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
	if fact.DriveFiles == 0 {
		check.Problems = append(check.Problems, "la cartella stock "+ref.ID+" non contiene file video: il pool non può fornire alcuna scena")
		return
	}
	if fact.Certified == 0 {
		check.Problems = append(check.Problems, fmt.Sprintf(
			"la cartella stock %s non contiene asset indicizzati nel catalogo (%d file video, 0 certificati): il pool shuffle del Master fallirebbe in PUBLISHING_DOCUMENTS",
			ref.ID, fact.DriveFiles))
		return
	}
	if len(fact.Unindexed) == 0 {
		return
	}
	sample := fact.Unindexed
	tail := ""
	if len(sample) > stockPoolUnindexedSampleLimit {
		tail = fmt.Sprintf(" e altri %d", len(sample)-stockPoolUnindexedSampleLimit)
		sample = sample[:stockPoolUnindexedSampleLimit]
	}
	check.Problems = append(check.Problems, fmt.Sprintf(
		"la cartella stock %s contiene %d file video non indicizzati su %d (es. %s%s): il pool shuffle può selezionarli e il final job fallirebbe in PUBLISHING_DOCUMENTS; indicizza i file o usa stock_bindings concreti",
		ref.ID, len(fact.Unindexed), fact.DriveFiles, strings.Join(sample, ", "), tail))
}
