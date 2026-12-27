// Package script — handler_preflight.go owns POST /api/script/preflight.
//
// Why a server-side preflight (2026-11-23, Augias r42): the CLI already ran
// the same Stage 0 checks, but every other client of the pipeline (the console,
// a remote operator, a script in ops/) had to re-implement them or discover the
// failure minutes into a run. The route answers the same question the command
// asks — "can this exact body start, and does every clip it binds exist, is it
// ACTIVE/READY, does it have a known duration and, when the segment burns
// subtitles, a text track?" — using the SAME validator the submit path uses
// (bindGenerateEnvelope → PayloadValidator) so a green preflight and a 400 can
// never disagree about the contract.
//
// What it deliberately does NOT do: no TTS, no GPU, no render, no job row. The
// compiled plan (certified renders, media certificates, frame-exact windows)
// still needs the resolved plan and stays validated during the run.
//
// STOCK IS NO LONGER OUTSIDE THE GATE (CS27-06, 2026-11-27). The route used to
// verify clips only, so a payload whose stock source could not be admitted
// answered ok=true and died at 85% in PUBLISHING_DOCUMENTS with "stock Drive
// file \"…\" has no saved media registry entry". It now resolves every
// output.stock_bindings entry through the same media registry the handoff reads
// and reports each source with the exact sentence the run would have failed
// with. Bytes still stay Master-owned: this reads producer-side metadata, never
// the stock bytes, and never runs stockpipeline.
//
// Response contract:
//
//	200  ok=true   — the body is admissible and every clip/stock source passed;
//	400            — the canonical ingress error (unknown field, contract
//	                 violation): the same body the submit would reject;
//	422  ok=false  — the body is valid but at least one clip/asset/stock source
//	                 would fail; the report lists every one with its problems;
//	200  unverified=true — a reader is not wired; the contract was checked but
//	                 the catalog/registry was not. Never reported as ok, and
//	                 `verified` stays false so a green contract cannot be read as
//	                 a verified catalog.
package script

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/script/gate"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/payloadcheck"
	scriptports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/ports"
	kernelaudio "github.com/Marcuss-ops/PipelineGen/internal/kernel/audio"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/runtimefacts"
)

// PreflightRoute registers POST /preflight on the script router group.
func (h *HandlerGenerate) PreflightRoute(r *gin.RouterGroup) {
	if h == nil {
		return
	}
	r.POST("/preflight", h.Preflight)
}

// SetAssetPreflight wires the catalog reader used by POST /preflight. It is a
// setter (not a constructor argument) so every existing NewHandlerGenerate
// caller — including the test fixtures — keeps its signature.
func (h *HandlerGenerate) SetAssetPreflight(reader AssetPreflightReader) {
	if h == nil {
		return
	}
	h.preflightAssets = reader
}

// SetSubtitlePreflight wires the canonical clip-subtitle predicate used by
// POST /preflight. It is the same prober the media runner receives, so the two
// gates cannot disagree about a READY-but-unusable transcript (ticket 16,
// P0-4). A nil prober is reported as unverified, never as a pass.
func (h *HandlerGenerate) SetSubtitlePreflight(prober scriptgen.ClipSubtitleProber) {
	if h == nil {
		return
	}
	h.preflightSubtitles = prober
}

// SetStockPreflight wires the media-registry reader (and, when available, the
// Drive folder reader) used by POST /preflight for stock sources. Both are
// optional, and an unwired reader is reported as unverified instead of being
// treated as a clean inventory.
func (h *HandlerGenerate) SetStockPreflight(reader StockPreflightReader, folders StockFolderPreflightReader) {
	if h == nil {
		return
	}
	h.preflightStock = reader
	h.preflightFolders = folders
}

// SetPublishingPreflight wires the social-catalog reader used by POST
// /preflight for publishing_targets that name a channel. A nil reader is
// reported as unverified when a payload relies on name resolution, never as a
// verified destination.
func (h *HandlerGenerate) SetPublishingPreflight(reader PublishingTargetPreflightReader) {
	if h == nil {
		return
	}
	h.preflightPublishing = reader
}

// SetDriveSubfolderPreflight wires the delivery-ledger reader used by POST
// /preflight to refuse a drive_subfolder_name another job already used. A nil
// reader degrades to a warning: the uniqueness cannot be proven, so it is never
// reported as a pass.
func (h *HandlerGenerate) SetDriveSubfolderPreflight(reader DriveSubfolderPreflightReader) {
	if h == nil {
		return
	}
	h.preflightDriveFolders = reader
}

// SetRecentScriptsPreflight wires the delivered-narrative ledger used by POST
// /preflight to refuse a text that copies an existing episode. A nil reader is
// reported as unverified, never as a pass.
func (h *HandlerGenerate) SetRecentScriptsPreflight(reader scriptports.RecentNarrativeReader) {
	if h == nil {
		return
	}
	h.preflightRecentScripts = reader
}

// SetRecentFailedSubmitPreflight wires the retry-budget ledger. A nil reader
// leaves the guard explicitly unverified in preflight and disables it at
// submit, never reporting an unproven green as a verified pass.
func (h *HandlerGenerate) SetRecentFailedSubmitPreflight(reader RecentFailedSubmitReader) {
	if h == nil {
		return
	}
	h.preflightRecentFailures = reader
}

// SetVoiceLanguagePreflight wires the configured voice lookup used by POST
// /preflight to refuse a certified voice/language impossibility (Remy + it-IT
// on Edge) before TTS spends attempts or produces French audio.
// SetClipSemanticPreflight wires the clip/brief similarity reader. A nil
// reader keeps the gate mounted and makes it report its clips as unmeasured.
func (h *HandlerGenerate) SetClipSemanticPreflight(reader ClipSemanticReader) {
	h.preflightClipSemantic = reader
}

func (h *HandlerGenerate) SetVoiceLanguagePreflight(voiceForLanguage func(language string) string) {
	if h == nil {
		return
	}
	h.voiceForLanguage = voiceForLanguage
}

// Preflight handles POST /api/script/preflight.
func (h *HandlerGenerate) Preflight(c *gin.Context) {
	// Same binding + validator as POST /generate: identical 400s, identical
	// unknown-field and retired-field handling.
	env, ok := bindGenerateEnvelope(c, h.validator)
	if !ok {
		return
	}
	h.services()
	report := h.preflightService.Report(c.Request.Context(), env)

	// A hard error is a refusal whatever else the report could not verify: an
	// unwired reader explains the missing checks, it does not excuse the ones the
	// route did perform. Before this rule, a report with errors[] and
	// unverified=true answered 200, so a client looking at the status saw green.
	status := http.StatusOK
	if len(report.Errors) > 0 {
		status = http.StatusUnprocessableEntity
	}
	c.JSON(status, report)
}

// buildPreflightReport is the whole verdict of the route: contract facts
// (clips, stock sources) measured against the wired readers, never a render.
func (h *HandlerGenerate) buildPreflightReport(ctx context.Context, env *scriptpkg.GenerationEnvelopeV2) preflightReport {
	report := preflightReport{Items: len(env.Items), DeliveryMode: preflightDeliveryMode(env)}
	report.Limits = collectEffectiveGeneratorLimits(env, h.validator)
	if report.DeliveryMode == "scene_assets_only" {
		report.Warnings = append(report.Warnings,
			"output.render.enabled=true renders scene assets only; set top-level final_job=true to request final MP4 composition and delivery")
	}
	collectPreflightTTSRate(env, &report)
	h.collectPreflightVoiceLanguages(env, &report)
	h.collectPreflightMotions(env, &report)
	h.collectPreflightEditorialSlots(env, &report)
	reqs := scriptpkg.CollectClipRequirements(env)
	report.Clips = len(reqs)
	// I/O-heavy independent collectors run in parallel with deterministic merge.
	h.runPreflightCollectors(ctx, env, &report, reqs)
	collectEpilogueLanguageCoverage(env, &report)
	collectFinalVideoObjectStoreGate(env, &report)
	collectFinalJobStockPoolIdentity(env, &report)
	collectSceneVisualCoverage(env, &report)
	collectFinalJobPlanDryRun(env, &report)
	collectDurationBudget(env, &report)
	collectFinalJobHandoff(env, &report)
	collectFinalJobCapabilities(ctx, env, &report)
	collectFixedSectionWindows(env, &report)
	collectStockSubtitleWarnings(env, &report)
	collectStockSummary(env, &report)
	// The submit path is the boundary where a statistically impossible
	// small-model budget stops being advisory: refuse it with 422 before the
	// run spends LLM/TTS/render time. payloadlint keeps the advisory band.
	report.Errors = append(report.Errors, payloadcheck.SubmissionErrors(env)...)
	report.Warnings = append(report.Warnings, payloadcheck.SubmissionWarnings(env)...)
	// A green preflight warms the SAME gate cache /generate reads (SG-03): a
	// direct generate with the same payload identity reuses this verdict instead
	// of repeating the reader I/O.
	if key := gateCacheKey(env); key != "" && len(report.Errors) == 0 {
		h.gateCache.Put(key, gate.Report{
			PayloadSHA256: scriptpkg.CanonicalPayloadSHA256(env),
			Verified:      true,
		})
	}
	report.GateErrors = gateErrorsFromMessages(report.Errors)
	report.OK = len(report.Errors) == 0 && !report.Unverified
	report.Verified = !report.Unverified
	return report
}

// collectFinalJobHandoff publishes the process-local wiring fact for a
// final_job payload and refuses the submission when this process cannot
// dispatch it. The boot-time fail-fast in wiring already stops a job-running
// mode without the handoff; this gate covers the explicit
// VELOX_ALLOW_NO_FINAL_JOB=1 opt-out, where the process is alive on purpose but
// a final_job=true request would still die after TTS and overlays
// (job_1796807398874630587_7b674811, 2026-12-09).
func collectFinalJobHandoff(env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if env == nil || report == nil || !env.FinalJob {
		return
	}
	wired := runtimefacts.FinalJobHandoffWired()
	report.FinalJobHandoffWired = &wired
	if wired {
		return
	}
	if strings.TrimSpace(os.Getenv("VELOX_ALLOW_NO_FINAL_JOB")) == "1" {
		report.Warnings = append(report.Warnings,
			"FINAL_JOB_HANDOFF_NOT_WIRED: this process opted out with VELOX_ALLOW_NO_FINAL_JOB=1; a final_job=true run would fail after TTS/overlay")
		return
	}
	report.Errors = append(report.Errors,
		"FINAL_JOB_HANDOFF_NOT_WIRED: this process cannot dispatch final_job=true (remote final-job handoff not wired); fix the media SSOT/Drive credentials, restart in a job-running mode, or set VELOX_ALLOW_NO_FINAL_JOB=1 if the payload is intentionally local-only")
}

// collectPreflightTTSRate validates every item's output.tts_rate with the same
// canonical normalizer the voiceover adapter uses, and reports the effective
// rate for the envelope. An invalid rate fails Stage 0 instead of surfacing
// minutes later as a TTS error.
func collectPreflightTTSRate(env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if env == nil || report == nil {
		return
	}
	seen := make(map[string]struct{})
	allExplicit := true
	for index, item := range env.Items {
		rate, source, err := kernelaudio.NormalizeTTSRate(item.Output.TTSRate)
		label := strings.TrimSpace(item.ID)
		if label == "" {
			label = fmt.Sprintf("items[%d]", index)
		}
		if err != nil {
			report.Errors = append(report.Errors, fmt.Sprintf(
				"%s: output.tts_rate=%q non valido: %v", label, item.Output.TTSRate, err))
			continue
		}
		if source == kernelaudio.TTSRateSourceDefault {
			allExplicit = false
		}
		seen[rate] = struct{}{}
	}
	switch len(seen) {
	case 0:
	case 1:
		for rate := range seen {
			report.EffectiveTTSRate = rate
		}
		if allExplicit {
			report.TTSRateSource = kernelaudio.TTSRateSourceExplicit
		} else {
			report.TTSRateSource = kernelaudio.TTSRateSourceDefault
		}
	default:
		report.EffectiveTTSRate = "mixed"
		report.TTSRateSource = kernelaudio.TTSRateSourceExplicit
	}
}

// BackgroundAvailabilityReader answers whether a selected plate can be
// materialized (CAS bytes with the certified hash, or a reachable Drive
// identity). A nil reader leaves the plate unverified, never green.
type BackgroundAvailabilityReader interface {
	BackgroundAvailable(ctx context.Context, assetID string) (bool, string, error)
}

// SetBackgroundPreflight wires the plate availability reader. A nil reader
// keeps the route contract-only and reports the resolved plate as unverified.
func (h *HandlerGenerate) SetBackgroundPreflight(reader BackgroundAvailabilityReader) {
	if h == nil {
		return
	}
	h.preflightBackground = reader
}

// collectPreflightBackground resolves the plate the SAME policy the builder
// will use (seed + channel, explicit asset wins) and refuses an unavailable
// one before TTS. mode=none and blur_source have no catalog plate to check.
