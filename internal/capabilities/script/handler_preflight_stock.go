package script

// handler_preflight_stock.go owns the stock, publishing-target, Drive-folder
// and per-asset preflight checks. They answer the same question as the main
// route: can this exact payload start, and does every source it binds exist?

import (
	"context"
	"fmt"
	"sort"
	"strings"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/pkg/concurrent"
)

// collectPreflightStock fills the per-source section. A stock source the Master
// cannot admit is exactly as fatal as a missing clip, and the route used to
// answer ok=true for both (CS27-06, r12/r14).
func (h *HandlerGenerate) collectPreflightStock(ctx context.Context, env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	refs := scriptpkg.CollectStockReferences(env)
	report.StockRefs = len(refs)
	switch {
	case len(refs) == 0:
		// No stock bound: nothing to verify in the registry.
	case h.preflightStock == nil:
		report.Unverified = true
		report.Errors = append(report.Errors, fmt.Sprintf(
			"stock: registro stock non collegato a questa istanza — %d riferimento/i non verificati", len(refs)))
	default:
		report.Stock = h.checkPreflightStock(ctx, refs)
		promoteUnmeasuredExtradataForFinalJob(env, report.Stock)
		for _, check := range report.Stock {
			for _, warning := range check.Warnings {
				report.Warnings = append(report.Warnings, "stock "+stockCheckLabel(check)+": "+warning)
			}
			if len(check.Problems) == 0 {
				continue
			}
			report.Errors = append(report.Errors, "stock "+stockCheckLabel(check)+": "+strings.Join(check.Problems, "; "))
		}
	}
}

// collectFinalJobStockPoolIdentity applies the same single-pool decision used
// by prewarm and final-job construction while the request is still at the
// preflight boundary. Multiple folders are a payload defect; discovering them
// after TTS and rendering only makes the operator pay for an impossible handoff.
func collectFinalJobStockPoolIdentity(env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if env == nil || report == nil || !env.FinalJob {
		return
	}
	req, err := scriptgen.BuildGenerateRequest(env, "preflight")
	if err != nil {
		// Contract validation already reports malformed input. Avoid adding a
		// second, less actionable error for the same invalid envelope.
		return
	}
	if _, err := scriptgen.FinalJobStockPoolFolder(req); err != nil {
		report.Errors = append(report.Errors, "stock pool: "+err.Error())
	}
}

// promoteUnmeasuredExtradataForFinalJob turns the advisory "avcC not measured"
// warning into a hard error for a final_job payload. The final job certifies the
// bytes and refuses a non-canonical extradata at assembly time (ticket 05), so a
// green preflight on an unmeasured source was a lie that cost the whole
// voiceover before failing (2026-12-09). Non-final payloads keep the warning:
// they may never reach the packet-copy path.
func promoteUnmeasuredExtradataForFinalJob(env *scriptpkg.GenerationEnvelopeV2, checks []stockPreflightCheck) {
	if env == nil || !env.FinalJob {
		return
	}
	for index := range checks {
		check := &checks[index]
		kept := check.Warnings[:0]
		for _, warning := range check.Warnings {
			if strings.Contains(warning, "extradata_sha256 assente in catalogo") {
				check.Problems = append(check.Problems, warning+
					" [SOURCE_CERTIFICATION_UNMEASURED: a final_job payload requires a measured extradata_sha256; ingest the stock with admin ingest-stock-folder or bind a certified asset]")
				continue
			}
			kept = append(kept, warning)
		}
		check.Warnings = kept
	}
}

// collectPreflightPublishing resolves every publishing_target that names a
// channel against the same catalog the final-job handoff delivers through.
//
// The two verdicts are deliberately different. A name that does not resolve
// (unknown, ambiguous, wrong workspace, unreadable catalog) is an ERROR: the
// handoff will refuse that target no matter what happens between now and
// delivery, so a green preflight would be a lie. A name that resolves to a
// destination the Master marks not publishable is a WARNING: the destination is
// correct and the block (quota, reauthorisation, an inactive account) is a
// state an operator can lift before the run, so the gate names it without
// refusing a payload that may be perfectly intentional.
//
// A target that carries destination_id is authoritative and reads no catalog:
// it is the same opaque identity the Master's planner hydrates, so a lookup
// could only disagree with the caller.
func (h *HandlerGenerate) collectPreflightPublishing(ctx context.Context, env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if env == nil || report == nil {
		return
	}
	for index, target := range env.PublishingTargets {
		if strings.TrimSpace(target.DestinationID) != "" {
			continue
		}
		label := publishingTargetLabel(index, target)
		if h.preflightPublishing == nil {
			report.Unverified = true
			report.Errors = append(report.Errors, label+
				": catalogo social non collegato a questa istanza — il nome del canale non è verificabile, e il handoff rifiuta un target senza destination_id")
			continue
		}
		fact, err := h.preflightPublishing.PreflightPublishingTarget(ctx, target.WorkspaceID, target.Platform, target.ChannelName)
		if err != nil {
			report.Errors = append(report.Errors, label+": "+err.Error())
			continue
		}
		if fact.Publishable {
			continue
		}
		reason := strings.TrimSpace(fact.BlockReason)
		if reason == "" {
			reason = "motivo non dichiarato"
		}
		name := strings.TrimSpace(target.ChannelName)
		destination := strings.TrimSpace(fact.DestinationID)
		if destination == "" {
			report.Warnings = append(report.Warnings, fmt.Sprintf(
				"%s: il canale %q non ha una destinazione nel catalogo Master del workspace %d (%s); il handoff non ha un piano di consegna per quel nome",
				label, name, target.WorkspaceID, reason))
			continue
		}
		report.Warnings = append(report.Warnings, fmt.Sprintf(
			"%s: il canale %q risolve su %s ma il Master lo segna non pubblicabile (%s); il handoff rifiuterà la consegna finché il blocco resta",
			label, name, destination, reason))
	}
}

// collectPreflightDriveFolders refuses a delivery folder a job is writing into
// right now, and warns about one that was already delivered.
//
// Two jobs sharing one drive_subfolder_name is not a naming taste: the renderer
// creates-or-reuses the child folder, so the second run writes into the first
// run's delivery — r6 started writing into r5's folder and r5 was deleted at
// 85%. That hazard is a race, so it is decided by the claiming job's status:
//
//   - claim held by a job that can still write (queued, running, finalizing…) →
//     ERROR: waiting or renaming makes the collision disappear.
//   - claim held by a finished job → WARNING naming that job: the folder holds a
//     delivered file, and overwriting it is the operator's decision, not a
//     decision this route may take on their behalf. Refusing here would block
//     every re-run of a project, and the 5/5 v30 payloads of 2026-12-06 all hit
//     exactly that on their own SUCCEEDED claims.
//
// A name the local ledger cannot be read for stays a warning (uniqueness
// unproven). The ledger covers in-flight submitted payloads and stored result
// payloads, so it is bounded by payload/result retention (ticket 10): a folder
// claimed before that window is not visible here; the payload still carries the
// folder's job identity when the operator includes it in the name.
func (h *HandlerGenerate) collectPreflightDriveFolders(ctx context.Context, env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if env == nil || report == nil {
		return
	}
	seen := make(map[string]int)
	for index, item := range env.Items {
		name := strings.TrimSpace(item.Output.Render.DriveSubfolderName)
		if name == "" {
			continue
		}
		label := strings.TrimSpace(item.ID)
		if label == "" {
			label = fmt.Sprintf("items[%d]", index)
		}
		if first, duplicate := seen[name]; duplicate {
			report.Errors = append(report.Errors, fmt.Sprintf(
				"%s: drive_subfolder_name %q è dichiarato anche da items[%d]; due item scriverebbero nella stessa cartella Drive",
				label, name, first))
			continue
		}
		seen[name] = index
		if h.preflightDriveFolders == nil {
			report.Warnings = append(report.Warnings, fmt.Sprintf(
				"%s: unicità della sottocartella Drive %q non verificabile — nessun ledger delle consegne collegato a questa istanza; se la cartella appartiene a un altro job, questo run ci scrive sopra",
				label, name))
			continue
		}
		claim, found, err := h.preflightDriveFolders.ClaimedDriveSubfolder(ctx, name)
		if err != nil {
			report.Warnings = append(report.Warnings, fmt.Sprintf(
				"%s: unicità della sottocartella Drive %q non verificata — lettura del ledger fallita: %v",
				label, name, err))
			continue
		}
		if !found {
			continue
		}
		owner := claim.JobID
		if owner == "" {
			owner = "job sconosciuto"
		}
		details := make([]string, 0, 2)
		if claim.Status != "" {
			details = append(details, claim.Status)
		}
		if claim.CreatedAt != "" {
			details = append(details, claim.CreatedAt)
		}
		suffix := ""
		if len(details) > 0 {
			suffix = " (" + strings.Join(details, ", ") + ")"
		}
		if driveSubfolderClaimInFlight(claim.Status) {
			// The r5/r6 hazard: the other job still owns the folder, so the two
			// writers would interleave. This is the only case the gate must stop.
			report.Errors = append(report.Errors, fmt.Sprintf(
				"%s: drive_subfolder_name %q è in scrittura dal job %s%s, che non è ancora terminale; il renderer riusa la cartella esistente, quindi i due run scriverebbero nella stessa cartella — scegli un nome nuovo (o includi l'id del job nel nome)",
				label, name, owner, suffix))
			continue
		}
		// A terminal claim names a delivery that is already closed. Refusing it
		// would turn every legitimate re-run into a rename: the v30 batch proved
		// it (5/5 refused by folders owned by SUCCEEDED jobs of the same project).
		// Overwriting a closed delivery is the operator's decision, so it warns
		// with the previous job named instead of blocking.
		report.Warnings = append(report.Warnings, fmt.Sprintf(
			"%s: drive_subfolder_name %q è già stato usato dal job %s%s; il renderer riusa la cartella esistente, quindi questo run sovrascriverà una consegna già chiusa — scegli un nome nuovo se non è intenzionale",
			label, name, owner, suffix))
	}
}

// driveSubfolderClaimInFlight reports whether a ledger claim still has a writer.
// The four terminal statuses of kernel/job are the only ones that can be
// overwritten on purpose; everything else (SCHEDULED included: it will write
// later) can collide with this run. An unknown status is treated as in-flight,
// because the gate cannot prove the other writer is done.
func driveSubfolderClaimInFlight(status string) bool {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "SUCCEEDED", "PARTIALLY_SUCCEEDED", "FAILED", "CANCELLED":
		return false
	default:
		return true
	}
}

func publishingTargetLabel(index int, target scriptpkg.PublishingTarget) string {
	label := fmt.Sprintf("publishing_targets[%d]", index)
	if name := strings.TrimSpace(target.ChannelName); name != "" {
		label += " (" + name + ")"
	}
	return label
}

// collectStockSubtitleWarnings names the contract mismatch that made the
// 2026-11-28 video look broken: a stock-backed item requested
// subtitles.enabled, but the remote composer deliberately replaces every
// stock scene's text with a zero-width space (CompositeVideoScene). The render
// succeeds and only the intro/clip scenes carry captions, so the operator must
// be told before spending a render — without turning a stylistic
// contradiction into a hard preflight failure.
func collectStockSubtitleWarnings(env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if env == nil || report == nil {
		return
	}
	for index, item := range env.Items {
		if item.MediaMode != scriptpkg.MediaModeStockOnly && item.MediaMode != scriptpkg.MediaModeMixed {
			continue
		}
		if item.Output.Render.Subtitles == nil || !item.Output.Render.Subtitles.Enabled {
			continue
		}
		label := strings.TrimSpace(item.ID)
		if label == "" {
			label = fmt.Sprintf("items[%d]", index)
		}
		report.Warnings = append(report.Warnings, fmt.Sprintf(
			"%s: media_mode=%s con subtitles.enabled=true — le scene stock restano deliberate caption-free nel render remoto; i sottotitoli coprono solo intro/clip. Rimuovi subtitles.enabled o usa clip_only se il testo deve seguire tutta la narrazione.",
			label, item.MediaMode))
	}
}

// checkPreflightAssets probes every bound clip's catalog fact. Ticket 05
// (2026-12-16): the probes are independent and each is a DB round-trip, so a
// Malanga payload with 84 segments ran them all in series. They now run with
// a bounded worker pool while preserving the declared requirement order. The
// architecture gate forbids raw goroutines in the transport package
// (TestStaticGate_NoConcreteInfrastructureInTransport), so the pool comes from
// pkg/concurrent instead of a local goroutine loop.
func (h *HandlerGenerate) checkPreflightAssets(ctx context.Context, reqs []scriptpkg.ClipRequirement) []assetPreflightCheck {
	if len(reqs) == 0 {
		return []assetPreflightCheck{}
	}
	// One batch lookup for every unique clip id when the reader supports it.
	if batch, ok := h.preflightAssets.(AssetPreflightBatchReader); ok {
		ids := make([]string, 0, len(reqs))
		seen := make(map[string]struct{}, len(reqs))
		for _, req := range reqs {
			if _, dup := seen[req.ClipID]; dup {
				continue
			}
			seen[req.ClipID] = struct{}{}
			ids = append(ids, req.ClipID)
		}
		facts, err := batch.PreflightAssetFactsBatch(ctx, ids)
		if err == nil {
			results := make([]assetPreflightCheck, 0, len(reqs))
			for _, req := range reqs {
				fact, found := facts[req.ClipID]
				results = append(results, preflightAssetCheckWithFact(req, fact, found, nil))
			}
			return results
		}
	}
	const maxParallel = 8
	// Bounded worker pool from pkg/concurrent: the transport package must not
	// spawn raw goroutines (TestStaticGate_NoConcreteInfrastructureInTransport).
	results, _ := concurrent.Map(ctx, reqs, maxParallel, func(ctx context.Context, _ int, req scriptpkg.ClipRequirement) (assetPreflightCheck, error) {
		return preflightAssetCheck(ctx, h.preflightAssets, req), nil
	})
	return results
}

// preflightAssetCheck is the pure verdict for one clip, split from the HTTP
// handler so the rules can be unit-tested without a router or a database.
func preflightAssetCheck(ctx context.Context, reader AssetPreflightReader, req scriptpkg.ClipRequirement) (check assetPreflightCheck) {
	check = assetPreflightCheck{ClipID: req.ClipID, Scenes: append([]string(nil), req.Scenes...)}
	if reader == nil {
		check.Problems = []string{"catalogo non collegato"}
		return check
	}
	fact, found, err := reader.PreflightAssetFacts(ctx, req.ClipID)
	return preflightAssetCheckWithFactErr(req, fact, found, err)
}

func preflightAssetCheckWithFact(req scriptpkg.ClipRequirement, fact AssetPreflightFact, found bool, factErr error) (check assetPreflightCheck) {
	return preflightAssetCheckWithFactErr(req, fact, found, factErr)
}

func preflightAssetCheckWithFactErr(req scriptpkg.ClipRequirement, fact AssetPreflightFact, found bool, err error) (check assetPreflightCheck) {
	check = assetPreflightCheck{ClipID: req.ClipID, Scenes: append([]string(nil), req.Scenes...)}
	if err != nil {
		// TP-02: a probe timeout is a named operational verdict; the old
		// generic message made the operator re-run instead of checking the
		// catalog transport.
		detail := strings.ToLower(err.Error())
		code := "ASSET_PROBE_FAILED"
		if strings.Contains(detail, "timeout") || strings.Contains(detail, "deadline") || strings.Contains(detail, "timed out") {
			code = "ASSET_PROBE_TIMEOUT"
		}
		check.Problems = []string{"catalogo non consultabile: " + err.Error() + " [" + code + "]"}
		return check
	}
	if !found {
		check.Problems = []string{"asset non trovato nel catalogo: nessuna riga in media_assets per l'id (atteso local_path o drive_link) [ASSET_NOT_REGISTERED]"}
		return check
	}
	check.DurationMS = fact.DurationMS
	check.ContentSHA256 = strings.ToLower(strings.TrimSpace(fact.ContentSHA256))
	check.LocalFileSHA256 = strings.ToLower(strings.TrimSpace(fact.LocalFileSHA256))
	if check.LocalFileSHA256 != "" && check.ContentSHA256 == "" {
		check.Problems = append(check.Problems, "CONTENT_SHA256_MISSING: local media was measured but its catalog identity cannot bind the certificate")
	}
	if check.LocalFileSHA256 != "" && check.ContentSHA256 != "" && check.LocalFileSHA256 != check.ContentSHA256 {
		check.Problems = append(check.Problems, fmt.Sprintf("CONTENT_SHA256_MISMATCH: local bytes %s do not match catalog identity %s", check.LocalFileSHA256, check.ContentSHA256))
	}
	if strings.EqualFold(strings.TrimSpace(fact.MediaType), "video") {
		if fact.VideoAssemblyReady == nil {
			check.Problems = append(check.Problems, "profilo video non misurato: certificare/normalizzare il file off-runtime prima di avviare il job")
		} else if !*fact.VideoAssemblyReady {
			detail := strings.Join(fact.VideoProblems, "; ")
			if detail == "" {
				detail = "bitstream non conforme"
			}
			check.Problems = append(check.Problems, "video non assembly-ready: "+detail+"; certificare/normalizzare il file off-runtime")
		}
	}
	if !strings.EqualFold(strings.TrimSpace(fact.LifecycleState), "ACTIVE") {
		check.Problems = append(check.Problems, "lifecycle_state="+fallbackValue(fact.LifecycleState, "sconosciuto")+" (serve ACTIVE)")
	}
	if !strings.EqualFold(strings.TrimSpace(fact.AssetState), "READY") {
		check.Problems = append(check.Problems, "asset_state="+fallbackValue(fact.AssetState, "sconosciuto")+" (serve READY)")
	}
	if fact.DurationMS <= 0 {
		check.Problems = append(check.Problems, "durata sconosciuta (duration_ms<=0: il renderer non ha una finestra valida) [ASSET_DURATION_UNVERIFIED]")
	} else if alignedMS := kernelmedia.FrameAlignedDurationMSFloor(fact.DurationMS, kernelmedia.CanonicalFPSNum, kernelmedia.CanonicalFPSDen); alignedMS > 0 && alignedMS != fact.DurationMS {
		// Ticket 12: a container duration such as 75,010ms at 24 fps describes
		// 1,800 frames (75,000ms), not 1,800.24. The old preflight was green and
		// the final job discovered the missing 10ms only at PUBLISHING, after
		// the whole render. Warn now and name the duration the assembler will
		// certify.
		check.Warnings = append(check.Warnings, fmt.Sprintf(
			"FRAME_ALIGNMENT: durata %d ms non è un multiplo esatto del frame a %d/%d fps; il final job la certifica come %d ms e non chiederà frame oltre la sorgente",
			fact.DurationMS, kernelmedia.CanonicalFPSNum, kernelmedia.CanonicalFPSDen, alignedMS))
	}
	// A declared editorial window must fit the catalog copy (CS27-06 step 3.4):
	// a clip cut for 52,01 s and used as 53,01 s used to fail mid-render. The
	// check only runs when the payload declares the window, so payloads that
	// derive it from the asset are never judged against a guess.
	windows := req.Windows
	if len(windows) == 0 && req.DurationMS > 0 {
		windows = []scriptpkg.ClipRequirementWindow{{StartMS: req.StartMS, DurationMS: req.DurationMS}}
	}
	for _, window := range windows {
		availableMS := fact.DurationMS
		if fact.StreamDurationMS > 0 {
			availableMS = fact.StreamDurationMS
		}
		windowCheck := assetWindowPreflightCheck{
			SceneID: window.SceneID, Languages: append([]string(nil), req.SubtitleLanguages...),
			StartMS: window.StartMS, RequestedDurationMS: window.DurationMS,
			AvailableVideoDurationMS: availableMS, AvailableFrames: fact.FrameCount,
			FPSNum: fact.FPSNum, FPSDen: fact.FPSDen, CertificateStatus: "catalog_only",
		}
		if check.LocalFileSHA256 != "" {
			if check.ContentSHA256 != "" && check.LocalFileSHA256 == check.ContentSHA256 {
				windowCheck.CertificateStatus = "physical_sha_verified"
			} else {
				windowCheck.CertificateStatus = "sha_mismatch"
			}
		} else if !fact.HasLocalFile {
			windowCheck.CertificateStatus = "deferred_until_materialization"
		}
		if fact.DurationMS <= 0 {
			windowCheck.Problem = "catalog duration unavailable"
			check.Windows = append(check.Windows, windowCheck)
			continue
		}
		windowBoundMS := fact.DurationMS
		if strings.EqualFold(strings.TrimSpace(fact.MediaType), "video") && fact.StreamDurationMS > 0 {
			windowBoundMS = fact.StreamDurationMS
		}
		resolved, windowErr := scriptpkg.ResolveClipPlaybackWindow(window.StartMS, window.DurationMS, windowBoundMS)
		if windowErr != nil {
			windowCheck.Problem = fmt.Sprintf("CLIP_WINDOW_INVALID [%d,%d): %s", window.StartMS, window.StartMS+window.DurationMS, windowErr.Error())
			check.Problems = append(check.Problems, windowCheck.Problem)
		} else if resolved.DurationMS != window.DurationMS && window.DurationMS > 0 {
			windowCheck.Warning = fmt.Sprintf(
				"CLIP_WINDOW_CLAMPED [%d,%d): richiesti %dms, certificati %dms; userò %dms",
				window.StartMS, window.StartMS+window.DurationMS, window.DurationMS, windowBoundMS, resolved.DurationMS)
			check.Warnings = append(check.Warnings, windowCheck.Warning)
		}
		if strings.EqualFold(strings.TrimSpace(fact.MediaType), "video") {
			physicalMS := fact.StreamDurationMS
			if physicalMS <= 0 {
				physicalMS = fact.DurationMS
			}
			if physicalMS > 0 && windowErr == nil {
				if err := validateRequestedFramesAgainstCatalog(resolved.StartMS, resolved.DurationMS, physicalMS); err != nil {
					windowCheck.Problem = err.Error()
					check.Problems = append(check.Problems, fmt.Sprintf("scene %s: %s", window.SceneID, err.Error()))
				}
			}
		}
		check.Windows = append(check.Windows, windowCheck)
	}
	if req.NeedSpeech && fact.TextTracks == 0 {
		check.Problems = append(check.Problems, "NO_SPEECH: nessuna traccia testo (il render sottotitoli fallirà dopo l'ASR)")
	}
	// Reachability is the OVL-06 verdict: a clip with neither a local binary
	// nor a Drive copy is a fatal preflight failure, named with the path the
	// resolver expects; a Drive-only clip is a warning, not a pass and not a
	// block.
	reachProblems, reachWarnings := scriptpkg.ClipMediaProblems(scriptpkg.ClipMediaReachability{
		ClipID:            req.ClipID,
		LocalPath:         fact.LocalPath,
		DriveLink:         fact.DriveLink,
		HasLocalFile:      fact.HasLocalFile,
		HasDriveFile:      fact.HasDriveFile,
		ObjectStoreSHA256: fact.ObjectStoreSHA256,
		HasObjectStore:    fact.HasObjectStore,
	})
	check.Problems = append(check.Problems, reachProblems...)
	check.Warnings = append(check.Warnings, reachWarnings...)
	check.OK = len(check.Problems) == 0
	return check
}

// clipRequestedFrames returns the start frame and frame count that the
// declared [start_ms, start_ms+duration_ms] window consumes on the output
// frame grid. The conversion is the SAME round-half-up formula used by
// audio.FrameResolver.FrameAt (LocalizedClipCompiler) and
// finaljob.FinalJobFrameAtUS — verified by TestFinalJobFrameGridParity.
func clipRequestedFrames(startMS, durationMS int64) (startFrame, frameCount int64) {
	fpsNum, fpsDen := int64(kernelmedia.CanonicalFPSNum), int64(kernelmedia.CanonicalFPSDen)
	frameAt := func(us int64) int64 {
		if us <= 0 {
			return 0
		}
		denominator := int64(1_000_000) * fpsDen
		return (us*fpsNum + denominator/2) / denominator
	}
	startFrame = frameAt(startMS * 1_000)
	endFrame := frameAt((startMS + durationMS) * 1_000)
	if endFrame <= startFrame {
		return 0, 0
	}
	return startFrame, endFrame - startFrame
}

// validateRequestedFramesAgainstCatalog rejects a declared window whose frame
// span exceeds the frames the physical asset carries on the output grid.
func validateRequestedFramesAgainstCatalog(startMS, durationMS, catalogMS int64) error {
	if durationMS <= 0 || catalogMS <= 0 {
		return nil
	}
	physicalFrames := catalogMS * int64(kernelmedia.CanonicalFPSNum) / (1_000 * int64(kernelmedia.CanonicalFPSDen))
	if physicalFrames <= 0 {
		return nil
	}
	startFrame, requestedFrames := clipRequestedFrames(startMS, durationMS)
	if requestedFrames <= 0 {
		return nil
	}
	if startFrame+requestedFrames > physicalFrames {
		return fmt.Errorf(
			"CLIP_FRAME_MISMATCH: finestra [%d,%d]ms richiede i frame [%d,%d) a %d/%d fps ma l'asset fisico ne certifica %d da %dms",
			startMS, startMS+durationMS, startFrame, startFrame+requestedFrames,
			kernelmedia.CanonicalFPSNum, kernelmedia.CanonicalFPSDen, physicalFrames, catalogMS)
	}
	return nil
}

func fallbackValue(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

// checkPreflightStock resolves every declared stock source sequentially, for
// the same reason checkPreflightAssets does: a registry lookup is one indexed
// read, and fanning out would need bounding for no measured benefit. Reported
// warning lookups (the Drive folder name) are cached per folder.
func (h *HandlerGenerate) checkPreflightStock(ctx context.Context, refs []scriptpkg.StockReference) []stockPreflightCheck {
	out := make([]stockPreflightCheck, 0, len(refs))
	folders := make(map[string]string, len(refs))
	for _, ref := range refs {
		out = append(out, h.preflightStockCheck(ctx, ref, folders))
	}
	return out
}

// ambiguousReferenceProblem explains an over-specified binding: which
// declaration to keep and which payload key to remove. The contract accepts one
// identity per binding, so "more than one" alone leaves the caller guessing
// (ticket 02, Sauce Walka session, 13 bindings rejected at once).
func ambiguousReferenceProblem(ref scriptpkg.StockReference) string {
	message := "riferimento ambiguo: il binding dichiara più sorgenti (" +
		strings.Join(ref.Declared, ", ") + "), ma il piano ne accetta una sola"
	if ref.Recommended == "" {
		return message
	}
	var remove []string
	seen := map[string]struct{}{}
	for _, declaration := range ref.Declared {
		if declaration == ref.Recommended {
			continue
		}
		kind, _, _ := strings.Cut(declaration, ":")
		key := stockBindingKey(kind)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		remove = append(remove, key)
	}
	sort.Strings(remove)
	return message + ". Tieni " + ref.Recommended + " e rimuovi " +
		strings.Join(remove, "/") + ": una sola identità per binding"
}

// stockBindingKey maps a reference kind back to the payload key the caller
// writes, so the error names the field and not only the value.
func stockBindingKey(kind string) string {
	switch kind {
	case scriptpkg.StockReferenceKindAsset:
		return "asset_id"
	case scriptpkg.StockReferenceKindDriveFile:
		return "drive_link"
	case scriptpkg.StockReferenceKindFolder:
		return "folder_id"
	default:
		return kind
	}
}

// stockWindowProblem refuses a declared source window that cannot fit the
// certified duration. A 1 ms tolerance absorbs container clock rounding; the
// Master itself rejects the compiled plan with source_range_out_of_bounds
// when source_in + source_duration exceeds the asset duration.
func stockWindowProblem(label string, startMS, endMS, durationUS int64) string {
	if endMS <= 0 || durationUS <= 0 {
		// No window or no measured duration: the pool gate reports this as
		// unverified elsewhere; it must not become a false refusal here.
		return ""
	}
	startUS := startMS * 1000
	endUS := endMS * 1000
	if startUS < 0 || endUS <= startUS {
		return label + ": finestra sorgente non valida (start_ms=" + fmt.Sprint(startMS) + ", end_ms=" + fmt.Sprint(endMS) + ")"
	}
	windowUS := endUS - startUS
	if windowUS <= durationUS+1000 {
		return ""
	}
	return fmt.Sprintf(
		"%s: STOCK_SOURCE_RANGE_OUT_OF_BOUNDS: finestra %d ms supera la durata certificata %d ms (source_in_us=%d source_duration_us=%d asset_duration_us=%d); riduci end_ms o usa un asset piu' lungo",
		label, endMS-startMS, durationUS/1000, startUS, windowUS, durationUS)
}

// preflightStockCheck is the pure verdict for one stock source, split from the
// HTTP handler so the rules can be unit-tested without a router or a database.
func (h *HandlerGenerate) preflightStockCheck(ctx context.Context, ref scriptpkg.StockReference, folders map[string]string) stockPreflightCheck {
	check := stockPreflightCheck{
		ItemID:    ref.ItemID,
		Kind:      stockReferenceKind(ref),
		Index:     ref.Index,
		Scene:     ref.SceneID,
		SegmentID: ref.SegmentID,
		Reference: ref.String(),
	}
	switch ref.Kind {
	case "":
		check.Problems = append(check.Problems, "nessuna sorgente stock: serve esattamente uno tra asset_id, drive_link e folder_id")
		return check
	case scriptpkg.StockReferenceKindAmbiguous:
		check.Problems = append(check.Problems, ambiguousReferenceProblem(ref))
		return check
	case scriptpkg.StockReferenceKindInvalid:
		check.Problems = append(check.Problems, "drive_link non è un URL Drive di file: "+ref.ID)
		return check
	case scriptpkg.StockReferenceKindFolder:
		// The pool is Master-expanded: the Producer never picks the file, so the
		// verdict is the folder it names plus whether EVERY video file in it is
		// resolvable by the registry the handoff reads. A shuffle over a folder
		// with one unindexed file is a pool that can fail at 85% (tickets
		// 50/54), so that is a problem, not a warning.
		check.Problems = append(check.Problems, h.stockFolderProblems(ctx, ref, folders)...)
		h.checkStockPool(ctx, ref, &check)
		return check
	}
	fact, found, err := h.preflightStock.PreflightStockFacts(ctx, StockPreflightRef{Kind: ref.Kind, ID: ref.ID})
	if err != nil {
		check.Problems = append(check.Problems, "registro stock non consultabile: "+err.Error())
		return check
	}
	if !found {
		check.Problems = append(check.Problems, stockReferenceMissingMessage(ref))
		return check
	}
	check.Resolved = true
	check.DurationUS = fact.DurationUS
	check.Certified = fact.ContentSHA256Len == 64
	check.VideoAssemblyReady = fact.VideoAssemblyReady
	if ref.Kind == scriptpkg.StockReferenceKindAsset && fact.DriveFileID != "" {
		check.ResolvedReference = scriptpkg.StockReferenceKindDriveFile + ":" + fact.DriveFileID
	}
	if fact.DurationUS <= 0 {
		check.Problems = append(check.Problems, "durata sconosciuta nel registro (duration_us<=0: il Master non ha una finestra valida)")
	} else if problem := stockWindowProblem("binding "+stockCheckLabel(check), ref.StartMs, ref.EndMs, fact.DurationUS); problem != "" {
		check.Problems = append(check.Problems, problem)
	}
	if !check.Certified {
		check.Problems = append(check.Problems, "SHA-256 assente nel registro: il riferimento non è certificabile dal Master")
	}
	// The decoder configuration separates the two cases: an unmeasured row is a
	// warning (the final job certifies the bytes), a measured foreign one is a
	// refusal. See handler_preflight_extradata.go for the rule and the remedy.
	source := strings.TrimSpace(fact.Name)
	if source == "" {
		source = ref.ID
	}
	problems, warnings := stockExtradataVerdict(source, fact.ExtradataSHA256)
	check.Problems = append(check.Problems, problems...)
	check.Warnings = append(check.Warnings, warnings...)
	// A source with no complete bitstream audit is refused before any job can
	// spend time on it. Missing facts are not a safe warning: the final job
	// packet-copies stock bytes and cannot repair them at assembly time.
	switch {
	case fact.VideoAssemblyReady == nil:
		check.Problems = append(check.Problems, source+
			": profilo video non misurato — SOURCE_CERTIFICATION_UNMEASURED: servono tutti i video_* facts e assembly_ready=true; indicizzare/certificare il file prima del montaggio")
	case !*fact.VideoAssemblyReady:
		detail := strings.Join(fact.VideoProblems, "; ")
		if detail == "" {
			detail = "bitstream non conforme"
		}
		check.Problems = append(check.Problems, source+
			": video non assembly-ready: "+detail+"; normalizzare/certificare il file (ffmpeg -c copy non basta) prima del job")
	}
	return check
}

func stockReferenceKind(ref scriptpkg.StockReference) string {
	if ref.PoolSlot {
		return "pool"
	}
	return "binding"
}

// stockReferenceMissingMessage reproduces the exact handoff failure
// (remote_final_job_resolve.go) so an operator reading the preflight sees the
// sentence the run would have died with, plus the id to act on.
func stockReferenceMissingMessage(ref scriptpkg.StockReference) string {
	if ref.Kind == scriptpkg.StockReferenceKindDriveFile {
		return fmt.Sprintf("stock Drive file %q has no saved media registry entry; run the stockpipeline first", ref.ID)
	}
	return fmt.Sprintf("stock asset %q non è nel media registry: seleziona un asset ingerito oppure referenzia il file Drive", ref.ID)
}

func stockCheckLabel(check stockPreflightCheck) string {
	parts := make([]string, 0, 3)
	if check.ItemID != "" {
		parts = append(parts, check.ItemID)
	}
	if check.SegmentID != "" {
		parts = append(parts, check.SegmentID)
	} else if check.Scene != "" {
		parts = append(parts, check.Scene)
	}
	id := check.Reference
	if id == "" {
		id = fmt.Sprintf("binding-%d", check.Index)
	}
	parts = append(parts, id)
	return strings.Join(parts, "/")
}

// stockFolderProblems names a pool folder that cannot belong to the declared
// project (r12: the payload pointed at the Augias folder while the project was
// DeGennaro; 2026-12-23: Whack payload pointed at the Corrado Malanga pool).
// The folder is the pool the Master expands, so a foreign folder is a wrong
// payload, not an editorial nuance: it blocks the submit with a typed code.
func (h *HandlerGenerate) stockFolderProblems(ctx context.Context, ref scriptpkg.StockReference, folders map[string]string) []string {
	name, cached := folders[ref.ID]
	if !cached && h.preflightFolders != nil {
		resolved, found, err := h.preflightFolders.PreflightStockFolderName(ctx, ref.ID)
		if err != nil {
			folders[ref.ID] = ""
			return []string{"cartella Drive " + ref.ID + " non verificabile: " + err.Error()}
		}
		if found {
			name = strings.TrimSpace(resolved)
		}
		folders[ref.ID] = name
	}
	project := strings.TrimSpace(ref.Project)
	if name == "" || project == "" {
		return nil
	}
	if stockFolderMatchesProject(name, project) {
		return nil
	}
	return []string{fmt.Sprintf(
		"STOCK_FOLDER_FOREIGN: la cartella Drive %q (%s) non appartiene al progetto dichiarato %q: verifica la folder_id",
		name, ref.ID, project)}
}

// stockFolderMatchesProject reports whether the Drive folder name echoes at
// least one significant token of the declared project. Tokens shorter than four
// characters are dropped ("de", "il"), and the boilerplate a run name carries
// is not required to appear in the folder title.
func stockFolderMatchesProject(folderName, project string) bool {
	tokens := stockProjectTokens(project)
	if len(tokens) == 0 {
		return true
	}
	normalized := normalizeStockToken(folderName)
	if normalized == "" {
		return true
	}
	for _, token := range tokens {
		if strings.Contains(normalized, token) {
			return true
		}
	}
	return false
}

func normalizeStockToken(value string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(value) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// stockProjectBoilerplateTokens are the words a run name shares with any
// project, so matching on them would prove nothing.
var stockProjectBoilerplateTokens = map[string]struct{}{
	"compilation": {},
	"final":       {},
	"video":       {},
	"videos":      {},
	"stock":       {},
	"assets":      {},
	"drive":       {},
	"project":     {},
	"edit":        {},
}

func stockProjectTokens(project string) []string {
	fields := strings.FieldsFunc(strings.ToLower(project), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	})
	tokens := make([]string, 0, len(fields))
	for _, field := range fields {
		if len(field) < 4 {
			continue
		}
		if _, boilerplate := stockProjectBoilerplateTokens[field]; boilerplate {
			continue
		}
		tokens = append(tokens, field)
	}
	return tokens
}
