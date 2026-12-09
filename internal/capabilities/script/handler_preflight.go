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
	"sort"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/animreg"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaregistry"
	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/payloadcheck"
	scriptports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/ports"
	kernelaudio "github.com/Marcuss-ops/PipelineGen/internal/kernel/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/audio/voicelanguage"
	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/runtimefacts"
)

// AssetPreflightFact is the narrow catalog view the gate reads. It mirrors the
// operator read model (GET /api/assets/operator/assets/:id) without importing
// it: the script capability must not depend on another capability's DTO.
type AssetPreflightFact struct {
	ClipID         string
	MediaType      string
	LifecycleState string
	AssetState     string
	DurationMS     int64
	TextTracks     int

	// Reachability facts (OVL-06): the resolver needs a local binary, or a
	// Drive reference when the segment allows a drive-only clip. Without
	// these the preflight could only say "asset non trovato" and leave the
	// operator without the path the resolver expects or the reason it is
	// unreachable.
	LocalPath    string
	DriveLink    string
	HasLocalFile bool
	HasDriveFile bool
	// ObjectStoreSHA256 identifies a durable content-addressed copy. The
	// final-job handoff performs a physical HEAD + size check before signing it.
	ObjectStoreSHA256 string
	HasObjectStore    bool
	// VideoAssemblyReady is nil when bitstream facts were never measured. An
	// empty slice means the source was measured and meets the copy-only profile.
	VideoAssemblyReady *bool
	VideoProblems      []string
}

// AssetPreflightReader resolves one clip's catalog facts. found=false means the
// id is not in the catalog (a 404 in the operator API), which is a preflight
// failure, never an empty success. A non-nil error means "not verified".
type AssetPreflightReader interface {
	PreflightAssetFacts(ctx context.Context, clipID string) (fact AssetPreflightFact, found bool, err error)
}

// Stock reference kinds are owned by the kernel walker (CollectStockReferences);
// the route re-exports them so adapters and tests name the same constants
// instead of re-typing the strings.
const (
	StockReferenceKindAsset     = scriptpkg.StockReferenceKindAsset
	StockReferenceKindDriveFile = scriptpkg.StockReferenceKindDriveFile
	StockReferenceKindFolder    = scriptpkg.StockReferenceKindFolder
	StockReferenceKindAmbiguous = scriptpkg.StockReferenceKindAmbiguous
	StockReferenceKindInvalid   = scriptpkg.StockReferenceKindInvalid
)

// StockPreflightRef names one stock source by the SINGLE identity the payload
// declared. Kind is one of scriptpkg.StockReferenceKindAsset / ...DriveFile: a
// binding that names two sources is rejected before it reaches the reader.
type StockPreflightRef struct {
	Kind string
	ID   string
}

// StockPreflightFact is the narrow media-registry view the stock gate reads. It
// mirrors what the remote handoff needs from the Producer: a saved duration and
// a usable content hash. Without both, remote_final_job_resolve.go refuses the
// handoff, so reporting them here is the difference between a preflight and a
// postmortem.
//
// The hash is carried as a LENGTH, not as a value: this fact already names a
// location (DriveFileID), and the media-identity rule forbids one struct from
// carrying a location next to a content address. The Producer never uses the
// digest itself — only whether the row has a certifiable one.
type StockPreflightFact struct {
	DriveFileID      string
	Name             string
	DurationUS       int64
	SizeBytes        int64
	ContentSHA256Len int
	ExtradataSHA256  string
}

// StockPreflightReader resolves one stock reference against the media registry.
// found=false means the registry has no row for that source, which is exactly
// the r14 failure; a non-nil error means "not verified".
type StockPreflightReader interface {
	PreflightStockFacts(ctx context.Context, ref StockPreflightRef) (fact StockPreflightFact, found bool, err error)
}

// StockFolderPreflightReader resolves a Drive folder id to its name so the gate
// can name a folder that does not belong to the declared project (r12: the
// payload pointed at the Augias folder while the project was DeGennaro).
type StockFolderPreflightReader interface {
	PreflightStockFolderName(ctx context.Context, folderID string) (name string, found bool, err error)
}

// StockPoolPreflightFact is the resolvability verdict of a stock pool folder:
// how many video files Drive lists, how many of them the media registry can
// certify, and — for the rest — whether the file is missing from the catalog or
// present but encoded outside the assembly lane. The remote Master shuffles the
// raw folder, so one uncertified file is enough to make the final job fail in
// PUBLISHING_DOCUMENTS after the render (tickets 50/54), and since ticket 20 a
// file can be indexed and still unusable (level 4.1, 2 B-frames, non-canonical
// avcC).
type StockPoolPreflightFact struct {
	DriveFiles int
	Certified  int
	Unindexed  []string
	// NotAssemblyReady names the indexed files whose measured bitstream is not
	// VELOX_ASSEMBLY_READY_V1, with the deficiencies that refused them.
	NotAssemblyReady []string
}

// StockPoolPreflightReader is the optional half of the folder gate that resolves
// the pool candidates against the same registry the final-job handoff reads.
// A reader that cannot list Drive or batch-resolve the catalog answers
// found=false ("not verified") instead of a false verdict.
type StockPoolPreflightReader interface {
	PreflightStockPool(ctx context.Context, folderID string) (fact StockPoolPreflightFact, found bool, err error)
}

// PublishingTargetPreflightFact is the narrow publishing-catalog view the gate
// reads: the opaque destination a channel name resolves to, and — when the
// Master refuses that destination — why. It mirrors the final-job handoff's
// resolution without importing it, so preflight and delivery can never consult
// two different social catalogs.
type PublishingTargetPreflightFact struct {
	DestinationID string
	Publishable   bool
	BlockReason   string
}

// PublishingTargetPreflightReader resolves one channel selection against the
// catalog the final-job handoff delivers through. An error means the selection
// is not resolvable at all (unknown, ambiguous, wrong workspace, catalog down)
// and carries the sentence the handoff would refuse with; a fact with
// Publishable=false is a channel that resolves but the Master currently blocks,
// which is a state an operator can lift and therefore a warning here.
type PublishingTargetPreflightReader interface {
	PreflightPublishingTarget(ctx context.Context, workspaceID int64, platform, channelName string) (fact PublishingTargetPreflightFact, err error)
}

// DriveSubfolderClaim is the local record of a Drive subfolder already used by
// a job. The name is the only thing that ties a run to its delivery folder, so
// two jobs sharing one name means the second run writes into the first run's
// folder — which is exactly what happened when r6 started delivering into r5's
// folder and r5 was deleted at 85%.
type DriveSubfolderClaim struct {
	JobID     string
	Status    string
	CreatedAt string
}

// DriveSubfolderPreflightReader answers whether a Drive subfolder name was
// already claimed by an earlier job, from the local delivery ledger (the stored
// result payloads). It reads no Drive state: the ledger says which names this
// instance has already delivered into, which is the fact the preflight needs.
type DriveSubfolderPreflightReader interface {
	ClaimedDriveSubfolder(ctx context.Context, name string) (claim DriveSubfolderClaim, found bool, err error)
}

// PreflightDeps is the optional dependency bag for POST /preflight. A nil
// Assets reader keeps the route mounted (contract-only) and reports
// unverified=true; the same rule applies to Stock and Publishing.
type PreflightDeps struct {
	Assets       AssetPreflightReader
	Stock        StockPreflightReader
	Folders      StockFolderPreflightReader
	Publishing   PublishingTargetPreflightReader
	DriveFolders DriveSubfolderPreflightReader
	Background   BackgroundAvailabilityReader
	// RecentScripts reads the delivered narratives the duplicate gate compares
	// against. nil leaves the check explicitly unverified.
	RecentScripts scriptports.RecentNarrativeReader
	// VoiceForLanguage resolves the configured Edge voice for a language.
	// nil leaves the voice/language check unverified (it is then enforced by
	// the TTS runner gate, but the preflight cannot name the pair early).
	VoiceForLanguage func(language string) string
	// ClipSemantic compares an intro/coda clip with the episode theme.
	// nil keeps the gate mounted and reports its clips as unmeasured.
	ClipSemantic ClipSemanticReader
	// Subtitles probes the canonical clip-subtitle predicate (cue usability,
	// source authority and cue coverage in the declared window). It must be the
	// same implementation the media runner uses; nil reports subtitled clips as
	// unverified instead of counting text_tracks rows.
	Subtitles scriptgen.ClipSubtitleProber
}

// assetPreflightCheck is the per-clip JSON verdict.
type assetPreflightCheck struct {
	ClipID     string   `json:"clip_id"`
	OK         bool     `json:"ok"`
	Scenes     []string `json:"scenes,omitempty"`
	DurationMS int64    `json:"duration_ms,omitempty"`
	Problems   []string `json:"problems,omitempty"`
	// Warnings are degradations the render can still survive (a clip with a
	// Drive copy but no local binary). They never flip ok, so a warning is
	// never read as a pass either: the two lists stay distinct in the JSON.
	Warnings []string `json:"warnings,omitempty"`
}

// stockPreflightCheck is the per-source JSON verdict. Resolved mirrors the
// asset gate: a source is resolved only when the registry produced the facts
// the handoff needs.
//
// Reference is ONE string ("asset:<id>", "drive_file:<id>", "folder:<id>") on
// purpose: a binding names one source, and a report that could print an asset id
// next to a Drive id would be the same dual truth the media-identity rule bans.
type stockPreflightCheck struct {
	ItemID    string `json:"item_id,omitempty"`
	Kind      string `json:"kind"` // "binding" | "pool"
	Index     int    `json:"index,omitempty"`
	Scene     string `json:"scene,omitempty"`
	SegmentID string `json:"segment_id,omitempty"`
	// Reference is the source the payload declared.
	Reference string `json:"reference,omitempty"`
	// ResolvedReference is the Drive identity the registry row added, when the
	// payload selected by asset id and the handoff needs the file.
	ResolvedReference string `json:"resolved_reference,omitempty"`
	Resolved          bool   `json:"resolved"`
	Certified         bool   `json:"certified"`
	DurationUS        int64  `json:"duration_us,omitempty"`
	// PoolDriveFiles/PoolCertified make a folder-pool verdict auditable without
	// re-listing Drive: the counts are the ones the gate resolved.
	PoolDriveFiles int      `json:"pool_drive_files,omitempty"`
	PoolCertified  int      `json:"pool_certified,omitempty"`
	Warnings       []string `json:"warnings,omitempty"`
	Problems       []string `json:"problems,omitempty"`
}

// finalJobPreflightSection states, for a final_job payload, WHERE the compiled
// plan is verified. The route cannot compile the plan: scene text comes from the
// generator and the timeline from certified audio, both after this call. Saying
// so explicitly keeps a green preflight from reading as "the plan is valid" —
// the verdict that matters is produced at hand-off by the plan dry-run, before
// any fragment is prepared or submitted.
type finalJobPreflightSection struct {
	// PlanDryRun is "deferred": the dry-run exists, it runs later.
	PlanDryRun string `json:"plan_dry_run"`
	Reason     string `json:"reason,omitempty"`
	// Checks run at hand-off, before the Master sees the plan.
	Checks []string `json:"checks,omitempty"`
	// Deferred checks need facts this route does not have.
	Deferred []string `json:"deferred,omitempty"`
}

// preflightReport is the JSON body of the route.
type preflightReport struct {
	OK           bool   `json:"ok"`
	Items        int    `json:"items"`
	Clips        int    `json:"clips"`
	DeliveryMode string `json:"delivery_mode"`
	// EffectiveTTSRate and TTSRateSource make the narration speed auditable
	// before any audio is synthesized: "mixed" means items requested different
	// rates and the per-item values stay authoritative.
	EffectiveTTSRate string                `json:"effective_tts_rate,omitempty"`
	TTSRateSource    string                `json:"tts_rate_source,omitempty"`
	Assets           []assetPreflightCheck `json:"assets,omitempty"`
	// StockRefs counts the declared stock sources, Stock carries the verdict of
	// each one. A payload with stock but no wired reader is unverified, never ok.
	StockRefs int                   `json:"stock_refs"`
	Stock     []stockPreflightCheck `json:"stock,omitempty"`
	Errors    []string              `json:"errors,omitempty"`
	// Warnings are contract mismatches the submit can still admit, kept
	// distinct from Errors so a warning never reads as a pass and never blocks.
	Warnings []string `json:"warnings,omitempty"`

	// Verified is true only when every declared source was actually read. It
	// never claims the sources are healthy: Ok answers that.
	Verified bool `json:"verified"`

	// Unverified is set when no catalog/registry reader is wired: the contract
	// was checked, the sources were not. It is explicit so a green contract can
	// never be read as a verified catalog.
	Unverified bool `json:"unverified,omitempty"`

	// FinalJob is present only for a final_job payload and reports where the
	// compiled plan is verified. It never turns a green contract into a plan
	// verdict nor a plan verdict into a contract error.
	FinalJob *finalJobPreflightSection `json:"final_job,omitempty"`

	// FinalJobHandoffWired answers, for a final_job payload, whether the process
	// answering this request can actually dispatch the render. A nil value
	// means the payload is not a final job. It never blocks on its own: the
	// submit gate for a missing handoff is the boot-time fail-fast in wiring.
	FinalJobHandoffWired *bool `json:"final_job_handoff_wired,omitempty"`

	// AutomaticMotionsExcluded lists automatic-pool motions removed because
	// the deployed Vulkan backend has no native node for them. Explicit pins
	// are errors, never silently replaced.
	AutomaticMotionsExcluded []string `json:"automatic_motions_excluded,omitempty"`

	// RenderUnits counts the fixed sections that will enter ClipRender, so an
	// operator can tell "4 intro clips" from "4 intro clips rendered".
	RenderUnits map[string]int `json:"render_units,omitempty"`

	// BackgroundResolved names the plate the selection policy would use, so
	// the operator sees the choice before the render.
	BackgroundResolved string `json:"background_resolved,omitempty"`

	// ScriptOverlap records the duplicate-text verdict (ticket 12). An
	// unverified verdict is explicit, never a silent pass.
	ScriptOverlap *scriptOverlapReport `json:"script_overlap,omitempty"`

	// StockSummary shows the declared stock source and its variety before the
	// submit, so a pool replaced by two fixed clips is visible metadata.
	StockSummary *stockSummaryReport `json:"stock_summary,omitempty"`
}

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
	report := h.buildPreflightReport(c.Request.Context(), env)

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
	if report.DeliveryMode == "scene_assets_only" {
		report.Warnings = append(report.Warnings,
			"output.render.enabled=true renders scene assets only; set top-level final_job=true to request final MP4 composition and delivery")
	}
	collectPreflightTTSRate(env, &report)
	h.collectPreflightVoiceLanguages(env, &report)
	h.collectPreflightMotions(env, &report)
	h.collectPreflightEditorialSlots(env, &report)
	h.collectPreflightClipSemantics(ctx, env, &report)
	h.collectPreflightBackground(ctx, env, &report)
	reqs := scriptpkg.CollectClipRequirements(env)
	report.Clips = len(reqs)
	h.collectPreflightAssets(ctx, reqs, &report)
	h.collectPreflightStock(ctx, env, &report)
	h.collectPreflightPublishing(ctx, env, &report)
	h.collectPreflightDriveFolders(ctx, env, &report)
	collectFinalJobPlanDryRun(env, &report)
	collectDurationBudget(env, &report)
	collectFinalJobHandoff(env, &report)
	collectFinalJobCapabilities(ctx, env, &report)
	collectFixedSectionWindows(env, &report)
	collectStockSubtitleWarnings(env, &report)
	collectStockSummary(env, &report)
	h.collectScriptOverlap(ctx, env, &report)
	// The submit path is the boundary where a statistically impossible
	// small-model budget stops being advisory: refuse it with 422 before the
	// run spends LLM/TTS/render time. payloadlint keeps the advisory band.
	report.Errors = append(report.Errors, payloadcheck.SubmissionErrors(env)...)
	report.Warnings = append(report.Warnings, payloadcheck.SubmissionWarnings(env)...)
	report.OK = len(report.Errors) == 0 && !report.Unverified
	report.Verified = !report.Unverified
	return report
}

// collectDurationBudget rejects a payload whose own text cannot fill the
// declared runtime. The 2026-12-09 incident delivered 5:30 videos against a
// ~30 minute request: /api/script/preflight returned ok, the LLM budget gate
// refused the long scenes, and the duration contract was never compared with
// the words the voice would actually speak. The estimate is text/rate based
// (EstimateRequestDuration), so it cannot be satisfied by inflating planned
// duration_ms windows that no audio fills.
func collectDurationBudget(env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if env == nil || report == nil {
		return
	}
	for index := range env.Items {
		item := &env.Items[index]
		spec := item.ScriptParams
		if spec.MinDurationMS <= 0 && spec.MaxDurationMS <= 0 {
			continue
		}
		// The estimate is per narrated segment. A payload that declares no
		// segment budgets has nothing to add up here; durationContractErrors
		// already owns the half-declared contract.
		if len(spec.Segments) == 0 {
			continue
		}
		label := strings.TrimSpace(item.ID)
		if label == "" {
			label = fmt.Sprintf("items[%d]", index)
		}
		estimate := scriptgen.EstimateRequestDuration(spec, item.Intro, item.Outro, item.Output.TTSRate)
		if estimate.UnknownSegments > 0 {
			report.Warnings = append(report.Warnings, fmt.Sprintf(
				"%s: DURATION_BUDGET_UNPROVEN: %d verbatim segment(s) declare no text or word budget; the runtime estimate cannot be compared with min_duration_ms=%d",
				label, estimate.UnknownSegments, spec.MinDurationMS))
			continue
		}
		if spec.MaxDurationMS > 0 && estimate.EstimatedMS > spec.MaxDurationMS {
			report.Errors = append(report.Errors, fmt.Sprintf(
				"%s: DURATION_BUDGET_OVERFLOW: estimated %ds exceeds max_duration_ms=%ds; shorten the text or keep the declared maximum honest",
				label, estimate.EstimatedMS/1000, spec.MaxDurationMS/1000))
		}
		if spec.MinDurationMS > 0 && estimate.EstimatedMS < spec.MinDurationMS {
			deficitMS := spec.MinDurationMS - estimate.EstimatedMS
			// 150 wpm is the canonical rate; naming the shortfall in words makes
			// the remedy concrete without pretending to know the voice's exact
			// pacing.
			missingWords := deficitMS * scriptpkg.DefaultSpeechWordsPerMinute / 60_000
			report.Errors = append(report.Errors, fmt.Sprintf(
				"%s: DURATION_BUDGET_SHORTFALL: text/rate estimate is %ds but min_duration_ms=%d (%ds short, about %d words at %d wpm). Add text or raise target_words; do NOT reduce the requested runtime",
				label, estimate.EstimatedMS/1000, spec.MinDurationMS/1000, deficitMS/1000, missingWords, scriptpkg.DefaultSpeechWordsPerMinute))
		}
	}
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
func (h *HandlerGenerate) collectPreflightBackground(ctx context.Context, env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if env == nil || report == nil {
		return
	}
	policy := mediaregistry.DefaultEditingAssetsPolicy()
	for index, item := range env.Items {
		label := strings.TrimSpace(item.ID)
		if label == "" {
			label = fmt.Sprintf("items[%d]", index)
		}
		mode := ""
		assetID := ""
		if background := item.Output.Render.Background; background != nil {
			mode = strings.ToLower(strings.TrimSpace(background.Mode))
			assetID = strings.TrimSpace(background.AssetID)
		}
		if mode == "none" || mode == "blur_source" {
			continue
		}
		if assetID == "" {
			plate, err := policy.SelectBackgroundForChannel(item.MotionSeed, item.ChannelID)
			if err != nil {
				report.Errors = append(report.Errors, fmt.Sprintf("%s: BACKGROUND_PLATE_UNAVAILABLE: %v", label, err))
				continue
			}
			assetID = plate.ID
		}
		if report.BackgroundResolved == "" {
			report.BackgroundResolved = assetID
		}
		if h.preflightBackground == nil {
			// The plate is still named (background_resolved), but without a
			// reader this route cannot prove availability. No warning: every
			// payload has a policy plate, and a per-job warning on all of them
			// would be noise that hides the real ones.
			continue
		}
		available, reason, err := h.preflightBackground.BackgroundAvailable(ctx, assetID)
		if err != nil {
			report.Unverified = true
			report.Errors = append(report.Errors, fmt.Sprintf("%s: BACKGROUND_PLATE_UNAVAILABLE: %s: %v", label, assetID, err))
			continue
		}
		if !available {
			if reason == "" {
				reason = "bytes non materializzabili"
			}
			report.Errors = append(report.Errors, fmt.Sprintf("%s: BACKGROUND_PLATE_UNAVAILABLE: %s: %s", label, assetID, reason))
		}
	}
}

// collectPreflightEditorialSlots validates media_plan.intro/post_segments
// before the builder promotes them into fixed scenes. The promotion is the
// only path that makes these clips visible to TTS, SFX and ClipRender; a
// payload that cannot be promoted must fail here, not produce a master whose
// intro is raw footage and whose coda shortened the scene.
func (h *HandlerGenerate) collectPreflightEditorialSlots(env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if env == nil || report == nil {
		return
	}
	introClips, postClips := 0, 0
	for index, item := range env.Items {
		label := strings.TrimSpace(item.ID)
		if label == "" {
			label = fmt.Sprintf("items[%d]", index)
		}
		if !env.FinalJob && (item.MediaPlan.Intro != nil || len(item.MediaPlan.PostSegments) > 0) {
			report.Warnings = append(report.Warnings, fmt.Sprintf(
				"%s: EDITORIAL_SLOTS_REQUIRE_FINAL_JOB: media_plan.intro/post_segments sono materializzati solo con final_job=true", label))
		}
		segments := make(map[string]struct{}, len(item.ScriptParams.Segments))
		for _, segment := range item.ScriptParams.Segments {
			if id := strings.TrimSpace(segment.ID); id != "" {
				segments[id] = struct{}{}
			}
		}
		if intro := item.MediaPlan.Intro; intro != nil {
			if err := validateEditorialClips(label, "intro", intro.Clips); err != nil {
				report.Errors = append(report.Errors, err.Error())
			}
			introClips += len(intro.Clips)
			if item.Intro != nil && !sameClipSequence(item.Intro.ClipIDs, visualClipIDs(intro.Clips)) {
				report.Errors = append(report.Errors, fmt.Sprintf(
					"%s: INTRO_CONFLICT: intro envelope e media_plan.intro dichiarano clip diverse", label))
			}
		}
		posts := make(map[string]struct{}, len(item.MediaPlan.PostSegments))
		for i, post := range item.MediaPlan.PostSegments {
			segmentID := strings.TrimSpace(post.SegmentID)
			if segmentID == "" {
				report.Errors = append(report.Errors, fmt.Sprintf("%s: POST_SEGMENT_UNKNOWN: post_segments[%d] senza segment_id", label, i))
				continue
			}
			if _, duplicate := posts[segmentID]; duplicate {
				report.Errors = append(report.Errors, fmt.Sprintf("%s: POST_SEGMENT_UNKNOWN: coda duplicata per %q", label, segmentID))
			}
			posts[segmentID] = struct{}{}
			if _, ok := segments[segmentID]; !ok {
				report.Errors = append(report.Errors, fmt.Sprintf("%s: POST_SEGMENT_UNKNOWN: %q non è in script_params.segments", label, segmentID))
			}
			if err := validateEditorialClips(label, "post_segments["+segmentID+"]", post.Clips); err != nil {
				report.Errors = append(report.Errors, err.Error())
			}
			postClips += len(post.Clips)
		}
	}
	if introClips+postClips > 0 {
		report.RenderUnits = map[string]int{
			"intro": introClips, "post": postClips, "scenes": len(env.Items),
		}
	}
}

func validateEditorialClips(label, section string, clips []mediadomain.VisualClip) error {
	if len(clips) == 0 {
		return fmt.Errorf("%s: %s: POST_SEGMENT_EMPTY/INTRO_CLIP_UNRESOLVED: nessuna clip dichiarata", label, section)
	}
	for i, clip := range clips {
		// duration_ms == 0 is the "whole clip" spelling (ticket 16, P0-2): the
		// catalog duration fills the window. A NEGATIVE duration is still a
		// malformed payload.
		if strings.TrimSpace(clip.AssetID) == "" || clip.DurationMs < 0 || clip.StartMs < 0 {
			return fmt.Errorf("%s: %s[%d]: asset_id, duration_ms >= 0 e start_ms non negativo sono obbligatori", label, section, i)
		}
	}
	return nil
}

func visualClipIDs(clips []mediadomain.VisualClip) []string {
	ids := make([]string, len(clips))
	for i, clip := range clips {
		ids[i] = strings.TrimSpace(clip.AssetID)
	}
	return ids
}

func sameClipSequence(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if strings.TrimSpace(a[i]) != strings.TrimSpace(b[i]) {
			return false
		}
	}
	return true
}

// collectPreflightMotions refuses an explicit motion the Vulkan backend cannot
// draw, and filters automatic pools instead of failing the whole payload. The
// check runs before TTS/render so a deterministic capability error costs zero
// attempts and never opens a GPU session.
func (h *HandlerGenerate) collectPreflightMotions(env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if env == nil || report == nil {
		return
	}
	for index, item := range env.Items {
		label := strings.TrimSpace(item.ID)
		if label == "" {
			label = fmt.Sprintf("items[%d]", index)
		}
		// An explicit pin is the operator's choice: rejecting it is the only
		// honest answer. The automatic pools below are filtered instead.
		if motion := strings.TrimSpace(item.ShortPhraseMotion); motion != "" {
			reportMotionUnsupported(report, label, motion)
		}
		for _, directive := range item.AnimationDirectives {
			if motion := strings.TrimSpace(directive.MotionID); motion != "" {
				reportMotionUnsupported(report, label, motion)
			}
		}
		pools := []struct {
			name    string
			motions []string
		}{
			{"image_motions", item.ImageMotions},
			{"image_with_text_motions", item.ImageWithTextMotions},
			{"entity_image_motions", item.EntityImageMotions},
			{"entity_caption_motions", item.EntityCaptionMotions},
		}
		for _, pool := range pools {
			kept, excluded := animreg.FilterVulkanSupported(pool.motions)
			for motion, reason := range excluded {
				report.AutomaticMotionsExcluded = append(report.AutomaticMotionsExcluded, motion)
				report.Warnings = append(report.Warnings, fmt.Sprintf(
					"%s: %s: MOTION_VULKAN_UNSUPPORTED motion=%s (%s) rimossa dal pool automatico",
					label, pool.name, motion, reason))
			}
			if len(pool.motions) > 0 && len(kept) == 0 {
				report.Errors = append(report.Errors, fmt.Sprintf(
					"%s: %s: MOTION_POOL_EMPTY: tutte le motion richieste non sono supportate da Vulkan", label, pool.name))
			}
		}
	}
	sort.Strings(report.AutomaticMotionsExcluded)
}

func reportMotionUnsupported(report *preflightReport, label, motion string) {
	if reason, unsupported := animreg.VulkanUnsupported(motion); unsupported {
		report.Errors = append(report.Errors, fmt.Sprintf(
			"%s: MOTION_VULKAN_UNSUPPORTED motion=%s: %s", label, motion, reason))
	}
}

// collectPreflightVoiceLanguages applies the same certification matrix as the
// TTS runner. It runs once per item language with the configured voice; an
// unsupported pair is a hard error, so the route answers 422 before any work.
func (h *HandlerGenerate) collectPreflightVoiceLanguages(env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if h == nil || h.voiceForLanguage == nil || env == nil || report == nil {
		return
	}
	seen := make(map[string]struct{})
	for index, item := range env.Items {
		language := strings.TrimSpace(item.Language)
		if language == "" {
			continue
		}
		voice := strings.TrimSpace(h.voiceForLanguage(language))
		if voice == "" {
			continue
		}
		key := strings.ToLower(language) + "|" + strings.ToLower(voice)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		if err := voicelanguage.Validate(language, voice); err != nil {
			label := strings.TrimSpace(item.ID)
			if label == "" {
				label = fmt.Sprintf("items[%d]", index)
			}
			report.Errors = append(report.Errors, fmt.Sprintf("%s: %v", label, err))
		}
	}
}

func preflightDeliveryMode(env *scriptpkg.GenerationEnvelopeV2) string {
	if env == nil {
		return "unknown"
	}
	if env.FinalJob {
		return "final_video"
	}
	for _, item := range env.Items {
		if item.Output.Render.Enabled {
			return "scene_assets_only"
		}
	}
	return "script_only"
}

// collectPreflightAssets fills the per-clip section. A nil catalog reader is
// reported as unverified, never as a green contract.
func (h *HandlerGenerate) collectPreflightAssets(ctx context.Context, reqs []scriptpkg.ClipRequirement, report *preflightReport) {
	switch {
	case len(reqs) == 0:
		// No clip bound (pure text run): nothing to verify in the catalog.
	case h.preflightAssets == nil:
		report.Unverified = true
		report.Errors = append(report.Errors, fmt.Sprintf(
			"asset: catalogo non collegato a questa istanza — %d clip(s) non verificati", len(reqs)))
	default:
		report.Assets = h.checkPreflightAssets(ctx, reqs)
		h.collectPreflightSubtitles(ctx, reqs, report.Assets, report)
		for _, check := range report.Assets {
			if check.OK {
				continue
			}
			where := check.ClipID
			if len(check.Scenes) > 0 {
				where += " (" + strings.Join(check.Scenes, ", ") + ")"
			}
			report.Errors = append(report.Errors, "asset "+where+": "+strings.Join(check.Problems, "; "))
		}
	}
}

// collectPreflightSubtitles runs the canonical clip-subtitle predicate for
// every speech-bearing requirement. It replaces the former `TextTracks == 0`
// count: a READY track with prompt-like text (or with all of its cues outside
// the rendered window) is a "1" for a row count and a render failure for the
// runner, which is exactly the 25-minute false green ticket 16 records.
//
// The verdict is attached to the same asset check the catalog produced, so a
// clip never appears both green and broken in one report.
func (h *HandlerGenerate) collectPreflightSubtitles(ctx context.Context, reqs []scriptpkg.ClipRequirement, checks []assetPreflightCheck, report *preflightReport) {
	if h == nil || report == nil {
		return
	}
	for i := range reqs {
		req := reqs[i]
		if !req.NeedSpeech {
			continue
		}
		if h.preflightSubtitles == nil {
			report.Unverified = true
			report.Warnings = append(report.Warnings, fmt.Sprintf(
				"asset %s: SUBTITLE_PREFLIGHT_UNWIRED: prober sottotitoli non collegato — usabilità delle tracce non verificata per le lingue %s",
				req.ClipID, strings.Join(req.SubtitleLanguages, ", ")))
			continue
		}
		languages := req.SubtitleLanguages
		if len(languages) == 0 {
			report.Warnings = append(report.Warnings, fmt.Sprintf(
				"asset %s: SUBTITLE_LANGUAGE_UNKNOWN: nessuna lingua dichiarata per un render con sottotitoli; il prober non può scegliere la traccia",
				req.ClipID))
			continue
		}
		for _, language := range languages {
			var err error
			if windowed, ok := h.preflightSubtitles.(scriptgen.ClipWindowSubtitleProber); ok && req.DurationMS > 0 {
				err = windowed.ProbeClipSubtitleWindow(ctx, req.ClipID, language, req.StartMS, req.StartMS+req.DurationMS)
			} else {
				err = h.preflightSubtitles.ProbeClipSubtitle(ctx, req.ClipID, language)
			}
			if err == nil {
				continue
			}
			if i < len(checks) {
				checks[i].Problems = append(checks[i].Problems, err.Error())
				checks[i].OK = false
			} else {
				report.Errors = append(report.Errors, "asset "+req.ClipID+": "+err.Error())
			}
		}
	}
}

// collectFinalJobPlanDryRun publishes the boundary of the final-job verdict.
//
// The route validates what the payload DECLARES; the compiled plan is a product
// of the run (scene text, overlay planning, certified audio). The dry-run itself
// therefore lives at hand-off, where the sealed plan and its runtime assets both
// exist and nothing has been submitted yet. This section exists so a caller
// reading a green preflight knows which part of the promise it got, instead of
// assuming the plan was checked.
func collectFinalJobPlanDryRun(env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if env == nil || report == nil || !env.FinalJob {
		return
	}
	report.FinalJob = &finalJobPreflightSection{
		PlanDryRun: "deferred",
		// The reason is measured, not generic: the compiled plan needs scene
		// text and the certified audio timeline (both produced after this call),
		// and on a stock_only payload the assets themselves are chosen by the
		// run. r12 died on an asset the payload never named (grep -c = 0), so a
		// plan synthesized here would be a second truth, not this payload.
		Reason: "il piano compilato esiste solo dopo il testo delle scene e l'audio certificato; " +
			"questa rotta verifica gli ingressi che il payload dichiara, non il piano. " +
			"Su un payload stock_only gli asset del piano sono scelti dalla run: r12 è morto su " +
			"un asset che il payload non nomina, quindi un piano sintetizzato qui sarebbe una " +
			"seconda verità da mantenere allineata al compilatore vero",
		Checks: []string{
			"ogni asset del piano presente nei runtime assets con Drive id, URL o source_uri",
			"SHA-256 e dimensione dell'asset coerenti con il piano",
			"finestra sorgente dentro la durata dichiarata dell'asset",
			"copertura della griglia frame e continuità dei segmenti",
			"griglia frame esatta per i segmenti trasportati come stock, che il Master copia interi (STOCK_SEGMENT_FRAME_SHORTFALL)",
			"binding esatto asset/segmento (ValidateFinalJobPlanBindingRules)",
		},
		Deferred: []string{
			"binding degli overlay: richiede il piano overlay, prodotto dopo il testo delle scene",
			"profilo avcC canonico sui byte: ticket 05",
			"durata dell'audio certificato contro la timeline dichiarata: richiede il TTS",
		},
	}
}

// collectFixedSectionWindows compares every protected intro/outro window with
// the clip durations the asset gate just measured. The section applies one
// window to all of its clips, so a window longer than the shortest clip makes
// the run fail in COMPILING_AUDIO after script, enrichment and TTS were already
// paid (ticket 16, 2026-12-06). Durations come from the same verdict the report
// publishes, so the gate never guesses.
func collectFixedSectionWindows(env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if env == nil || report == nil || len(report.Assets) == 0 {
		return
	}
	durations := make(map[string]int64, len(report.Assets))
	for _, check := range report.Assets {
		if check.DurationMS > 0 {
			durations[check.ClipID] = check.DurationMS
		}
	}
	if len(durations) == 0 {
		return
	}
	for index := range env.Items {
		item := &env.Items[index]
		label := strings.TrimSpace(item.ID)
		if label == "" {
			label = fmt.Sprintf("items[%d]", index)
		}
		for _, pair := range []struct {
			name    string
			section *scriptpkg.FixedSection
		}{{name: "intro", section: item.Intro}, {name: "outro", section: item.Outro}} {
			problems := scriptpkg.FixedSectionWindowErrors(pair.section, durations)
			if len(problems) == 0 {
				continue
			}
			report.Errors = append(report.Errors, label+": "+pair.name+" "+strings.Join(problems, "; "))
		}
		// media_plan.intro and post_segments are materialized by the final-job
		// builder, so their windows must obey the SAME rule (ticket 16, P0-2).
		if intro := item.MediaPlan.Intro; intro != nil {
			report.Errors = append(report.Errors, editorialWindowErrors(label, "media_plan.intro", intro.Clips, durations)...)
		}
		for _, post := range item.MediaPlan.PostSegments {
			section := "media_plan.post_segments[" + strings.TrimSpace(post.SegmentID) + "]"
			// A post-segment becomes its own audio scene before any asset is
			// resolved, so duration_ms: 0 has no catalog duration to borrow:
			// demand the window instead of silently dropping the coda.
			for i, clip := range post.Clips {
				if clip.DurationMs == 0 {
					report.Errors = append(report.Errors, fmt.Sprintf(
						"%s: %s[%d] %s: CLIP_DURATION_REQUIRED: duration_ms: 0 non è risolvibile per un post_segment; dichiara la finestra",
						label, section, i, clip.AssetID))
				}
			}
			report.Errors = append(report.Errors, editorialWindowErrors(label, section, post.Clips, durations)...)
		}
	}
}

// editorialWindowErrors applies ResolveClipPlaybackWindow to every visual clip
// the final-job builder will materialize. duration_ms == 0 resolves to the
// catalog duration, so no agent has to copy milliseconds by hand; an explicit
// short window without start_ms is refused with the exact delta.
func editorialWindowErrors(label, section string, clips []mediadomain.VisualClip, durations map[string]int64) []string {
	var out []string
	for i, clip := range clips {
		catalogMS, known := durations[strings.TrimSpace(clip.AssetID)]
		if !known {
			// The asset section already reports an unknown/missing clip; do not
			// invent a second verdict from a duration this route does not have.
			continue
		}
		if _, err := scriptpkg.ResolveClipPlaybackWindow(clip.StartMs, clip.DurationMs, catalogMS); err != nil {
			out = append(out, fmt.Sprintf("%s: %s[%d] %s: CLIP_DURATION_MISMATCH: %s", label, section, i, clip.AssetID, err.Error()))
		}
	}
	return out
}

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
			if len(check.Problems) == 0 {
				continue
			}
			report.Errors = append(report.Errors, "stock "+stockCheckLabel(check)+": "+strings.Join(check.Problems, "; "))
		}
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

// checkPreflightAssets resolves every requirement sequentially. The
// architecture gate forbids raw goroutines in the transport layer
// (TestStaticGate_NoConcreteInfrastructureInTransport), and a catalog read per
// clip is a single indexed lookup: a 22-clip payload is one short request, not
// a fan-out that would need bounding. Parallelism, when it is needed, belongs
// behind the port (a read model that batches), not in the handler.
func (h *HandlerGenerate) checkPreflightAssets(ctx context.Context, reqs []scriptpkg.ClipRequirement) []assetPreflightCheck {
	out := make([]assetPreflightCheck, 0, len(reqs))
	for _, req := range reqs {
		out = append(out, preflightAssetCheck(ctx, h.preflightAssets, req))
	}
	return out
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
	if err != nil {
		check.Problems = []string{"catalogo non consultabile: " + err.Error()}
		return check
	}
	if !found {
		check.Problems = []string{"asset non trovato nel catalogo: nessuna riga in media_assets per l'id (atteso local_path o drive_link)"}
		return check
	}
	check.DurationMS = fact.DurationMS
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
		check.Problems = append(check.Problems, "durata sconosciuta (duration_ms<=0: il renderer non ha una finestra valida)")
	}
	// A declared editorial window must fit the catalog copy (CS27-06 step 3.4):
	// a clip cut for 52,01 s and used as 53,01 s used to fail mid-render. The
	// check only runs when the payload declares the window, so payloads that
	// derive it from the asset are never judged against a guess.
	if req.DurationMS >= 0 && fact.DurationMS > 0 {
		// ONE rule for both directions (ticket 16, P0-2). The old check only
		// refused overflow, so a full-clip window shorter than the physical clip
		// (14s declared, 17s rendered) passed and the final job refused it after
		// 90 renders. A genuine short trim must declare start_ms > 0.
		if _, err := scriptpkg.ResolveClipPlaybackWindow(req.StartMS, req.DurationMS, fact.DurationMS); err != nil {
			check.Problems = append(check.Problems, "CLIP_DURATION_MISMATCH: "+err.Error())
		}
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
		check.Problems = append(check.Problems, "riferimento ambiguo: il binding dichiara più sorgenti ("+strings.Join(ref.Declared, ", ")+") ma il piano ne accetta una sola")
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
		check.Warnings = append(check.Warnings, h.stockFolderWarnings(ctx, ref, folders)...)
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
	if ref.Kind == scriptpkg.StockReferenceKindAsset && fact.DriveFileID != "" {
		check.ResolvedReference = scriptpkg.StockReferenceKindDriveFile + ":" + fact.DriveFileID
	}
	if fact.DurationUS <= 0 {
		check.Problems = append(check.Problems, "durata sconosciuta nel registro (duration_us<=0: il Master non ha una finestra valida)")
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

// stockFolderWarnings names a folder that cannot belong to the declared project
// (r12: the payload pointed at the Augias folder while the project was
// DeGennaro). It is a warning, never a verdict: Drive folder naming is
// editorial, so a mismatch asks the operator to check rather than refusing a
// payload that may be perfectly deliberate.
func (h *HandlerGenerate) stockFolderWarnings(ctx context.Context, ref scriptpkg.StockReference, folders map[string]string) []string {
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
		"la cartella Drive %q (%s) non appartiene al progetto dichiarato %q: verifica la folder_id",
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
