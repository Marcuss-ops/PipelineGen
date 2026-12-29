package script

import (
	"context"
	"fmt"
	"strings"

	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/pkg/concurrent"
)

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
		if fact.BindingOrphan {
			check.Problems = []string{"binding media_bindings punta a un asset_id senza riga in media_assets [BRIDGE_ASSET_UNRESOLVED]"}
			return check
		}
		check.Problems = []string{"asset non trovato nel catalogo: nessuna riga in media_assets per l'id (atteso local_path o drive_link) [ASSET_NOT_REGISTERED]"}
		return check
	}
	// A registered row whose lifecycle explicitly says the bytes are gone is a
	// different operational verdict from a missing catalog row. Do not infer it
	// from an unset HasLocalFile: many legacy readers do not populate that fact.
	state := strings.ToUpper(strings.TrimSpace(fact.LifecycleState))
	if (state == "MISSING" || state == "UNREADABLE" || state == "EXPIRED") &&
		!fact.HasLocalFile && !fact.HasDriveFile && !fact.HasObjectStore {
		check.Problems = []string{"asset registrato ma senza contenuto leggibile: local_path, drive_link e object store assenti [ASSET_UNREADABLE]"}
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
