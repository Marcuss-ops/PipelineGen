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

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediaregistry"
	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/framegate"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/payloadcheck"
	scriptports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/ports"
	kernelaudio "github.com/Marcuss-ops/PipelineGen/internal/kernel/audio"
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
	// StreamDurationMS is the measured video-stream duration (metadata key
	// video_stream_duration_ms) when the asset was probed by assemblyready.
	// It is bounded by nb_frames and can be shorter than the container
	// DurationMS; the frame-budget check prefers it when present.
	StreamDurationMS int64
	FrameCount       int64
	FPSNum           int64
	FPSDen           int64
	ContentSHA256    string
	// LocalFileSHA256 is measured from the bytes currently at LocalPath. When
	// present it lets the preflight bind the physical video probe to the
	// catalog's immutable content address instead of trusting stale metadata.
	LocalFileSHA256 string
	TextTracks      int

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
	// VideoAssemblyReady is nil when the stock row carries no measured
	// bitstream facts. A measured false is a refusal: the final job
	// packet-copies the source and cannot repair a non-zero first PTS
	// (ticket 2026-12-11-saucedat-stock/01).
	VideoAssemblyReady *bool
	VideoProblems      []string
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
	// MinDurationUS is the shortest certified source in the pool. A pool
	// window longer than this can be assigned to that source by the Master's
	// shuffle and fail in PUBLISHING_DOCUMENTS; zero means "not measured".
	MinDurationUS int64
	Unindexed     []string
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
	Assets     AssetPreflightReader
	Stock      StockPreflightReader
	Folders    StockFolderPreflightReader
	Delivery   DeliveryPreflightPorts
	Background BackgroundAvailabilityReader
	Script     ScriptPreflightPorts
}

// ScriptPreflightPorts bundles the script-generation preflight adapters so the
// dependency bag stays within the mandatory-port cap (max_struct_deps).
type ScriptPreflightPorts struct {
	// Semantic proves the configured semantic engine answers a minimal
	// fixture in the payload language. nil keeps the route contract-only.
	Semantic SemanticEngineProbe
	// RecentScripts reads the delivered narratives the duplicate gate compares
	// against. nil leaves the check explicitly unverified.
	RecentScripts scriptports.RecentNarrativeReader
	// RecentFailures reads terminal failed/cancelled submit attempts so a
	// third run of the same payload can be refused before it queues.
	RecentFailures RecentFailedSubmitReader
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

// DeliveryPreflightPorts bundles the two delivery-side readers so the
// dependency bag stays within the mandatory-port cap (max_struct_deps).
type DeliveryPreflightPorts struct {
	Publishing   PublishingTargetPreflightReader
	DriveFolders DriveSubfolderPreflightReader
}

// assetPreflightCheck is the per-clip JSON verdict.
type assetPreflightCheck struct {
	ClipID          string                      `json:"clip_id"`
	OK              bool                        `json:"ok"`
	Scenes          []string                    `json:"scenes,omitempty"`
	DurationMS      int64                       `json:"duration_ms,omitempty"`
	ContentSHA256   string                      `json:"content_sha256,omitempty"`
	LocalFileSHA256 string                      `json:"local_file_sha256,omitempty"`
	Windows         []assetWindowPreflightCheck `json:"windows,omitempty"`
	Problems        []string                    `json:"problems,omitempty"`
	// Warnings are degradations the render can still survive (a clip with a
	// Drive copy but no local binary). They never flip ok, so a warning is
	// never read as a pass either: the two lists stay distinct in the JSON.
	Warnings []string `json:"warnings,omitempty"`
}

type assetWindowPreflightCheck struct {
	SceneID                  string   `json:"scene_id,omitempty"`
	Languages                []string `json:"languages,omitempty"`
	StartMS                  int64    `json:"start_ms"`
	RequestedDurationMS      int64    `json:"requested_duration_ms"`
	AvailableVideoDurationMS int64    `json:"available_video_duration_ms,omitempty"`
	AvailableFrames          int64    `json:"available_frames,omitempty"`
	FPSNum                   int64    `json:"fps_num,omitempty"`
	FPSDen                   int64    `json:"fps_den,omitempty"`
	CertificateStatus        string   `json:"certificate_status"`
	Problem                  string   `json:"problem,omitempty"`
	Warning                  string   `json:"warning,omitempty"`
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
	// VideoAssemblyReady is nil when the referenced bitstream has not been
	// fully measured. final_job promotes that state to an error.
	VideoAssemblyReady *bool `json:"video_assembly_ready,omitempty"`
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
	// DeferredChecks names the missing input of each deferred check, so an
	// operator knows what unblocks it instead of reading a bare "deferred".
	DeferredChecks []deferredPreflightCheck `json:"deferred_checks,omitempty"`
}

// deferredPreflightCheck is one deferred plan check and the fact that unblocks
// it. Both fields are required: a deferred check without its dependency would
// be the same undiagnosable verdict the section exists to prevent.
type deferredPreflightCheck struct {
	Check    string `json:"check"`
	Requires string `json:"requires"`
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
	EffectiveTTSRate string                     `json:"effective_tts_rate,omitempty"`
	TTSRateSource    string                     `json:"tts_rate_source,omitempty"`
	Limits           *effectiveGeneratorLimits  `json:"effective_limits,omitempty"`
	Assets           []assetPreflightCheck      `json:"assets,omitempty"`
	EpilogueCoverage []epilogueLanguageCoverage `json:"epilogue_coverage,omitempty"`
	FrameGate        *framegate.Report          `json:"framegate,omitempty"`
	// StockRefs counts the declared stock sources, Stock carries the verdict of
	// each one. A payload with stock but no wired reader is unverified, never ok.
	StockRefs int                   `json:"stock_refs"`
	Stock     []stockPreflightCheck `json:"stock,omitempty"`
	Errors    []string              `json:"errors,omitempty"`
	// DuplicateRetry is "verified" when the retry-budget ledger answered and
	// "unverified" when no reader is wired. It is audit metadata, not a
	// warning: an unwired guard is not a payload defect.
	DuplicateRetry string `json:"duplicate_retry,omitempty"`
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

	// SemanticEngine is the verdict of the engine probe: "ok" or the failure
	// code. Empty means the route has no probe wired and proves nothing.
	SemanticEngine string `json:"semantic_engine,omitempty"`

	// BackgroundFallbackFrom names the first plate the policy had to skip
	// because it was not materializable. It is empty when the preferred plate
	// was used, so a green run never hides a fallback.
	BackgroundFallbackFrom string `json:"background_fallback_from,omitempty"`

	// ScriptOverlap records the duplicate-text verdict (ticket 12). An
	// unverified verdict is explicit, never a silent pass.
	ScriptOverlap *scriptOverlapReport `json:"script_overlap,omitempty"`
	// OverlapAuthorization mirrors the audited override proof at the top
	// level of the report, when an override was authorized.
	OverlapAuthorization *scriptpkg.ScriptOverlapAuthorization `json:"overlap_authorization,omitempty"`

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
	report.Limits = collectEffectiveGeneratorLimits(env, h.validator)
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
	h.collectPreflightSemanticEngine(ctx, env, &report)
	reqs := scriptpkg.CollectClipRequirements(env)
	report.Clips = len(reqs)
	h.collectPreflightAssets(ctx, reqs, &report)
	h.collectPreflightFrameGate(ctx, env, reqs, &report)
	h.collectPreflightStock(ctx, env, &report)
	collectEpilogueLanguageCoverage(env, &report)
	collectFinalVideoObjectStoreGate(env, &report)
	collectFinalJobStockPoolIdentity(env, &report)
	collectSceneVisualCoverage(env, &report)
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
	h.collectDuplicateRetryGuard(ctx, env, &report)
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
		estimate := scriptgen.EstimateRequestDurationForLanguage(spec, item.Intro, item.Outro, item.Output.TTSRate, item.Language)
		// In a final job the post-segment codas ARE materialized as fixed-media
		// audio scenes (finalJobAudioInput): their original clip audio extends the
		// certified master (v21: 2.571 s). They must therefore count in the
		// estimate exactly when they will exist (env.FinalJob), or the preflight
		// refuses a valid 30–45 min master (ST-03).
		if env.FinalJob {
			for _, post := range item.MediaPlan.PostSegments {
				estimate.EstimatedMS += post.TargetDurationMs
			}
		}
		if estimate.UnknownSegments > 0 {
			report.Errors = append(report.Errors, fmt.Sprintf(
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
		// An explicit asset is the author's decision: an unavailable one is a
		// hard error. A plate the policy picks is a preference: an unavailable
		// one must fall back (or be dropped), never block a job that never asked
		// for it. Conflating the two is what turned one dead Drive file into a
		// refusal of every payload (ticket 01, 2026-12-12).
		explicitAsset := assetID != ""
		if !explicitAsset {
			if h.preflightBackground == nil {
				plate, err := policy.SelectBackgroundForChannel(item.MotionSeed, item.ChannelID)
				if err != nil {
					report.Errors = append(report.Errors, fmt.Sprintf("%s: BACKGROUND_PLATE_UNAVAILABLE: %v", label, err))
					continue
				}
				report.recordBackgroundResolved(plate.ID)
				continue
			}
			plate, skipped, err := policy.SelectAvailableBackground(item.MotionSeed, item.ChannelID, h.backgroundAvailableFunc())
			if err != nil {
				report.Warnings = append(report.Warnings, fmt.Sprintf(
					"%s: BACKGROUND_PLATE_NONE_AVAILABLE: nessun plate del pool è disponibile; il job usa lo sfondo neutro (%v)", label, err))
				continue
			}
			if len(skipped) > 0 {
				report.Warnings = append(report.Warnings, fmt.Sprintf(
					"%s: BACKGROUND_PLATE_FALLBACK: %s non disponibile, uso %s", label, strings.Join(skipped, ", "), plate.ID))
				report.recordBackgroundFallback(skipped[0], plate.ID)
			}
			report.recordBackgroundResolved(plate.ID)
			continue
		}
		report.recordBackgroundResolved(assetID)
		if h.preflightBackground == nil {
			// The plate is named (background_resolved), but without a reader this
			// route cannot prove availability. No warning: a per-job warning on
			// every payload would be noise that hides the real ones.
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

// backgroundAvailableFunc adapts the wired reader to the policy predicate.
// The interface intentionally stays one method: a reader that cannot memoize
// still works, it just asks once per candidate.
func (h *HandlerGenerate) backgroundAvailableFunc() func(string) bool {
	if h == nil || h.preflightBackground == nil {
		return nil
	}
	if fn, ok := h.preflightBackground.(interface{ AvailableFunc() func(string) bool }); ok {
		return fn.AvailableFunc()
	}
	return func(assetID string) bool {
		ok, _, _ := h.preflightBackground.BackgroundAvailable(context.Background(), assetID)
		return ok
	}
}

// recordBackgroundResolved keeps the first resolved plate. Later items inform
// the operator about their own fallback through warnings; the top-level field
// stays the plate the first item will render.
func (r *preflightReport) recordBackgroundResolved(assetID string) {
	if r == nil || r.BackgroundResolved != "" || assetID == "" {
		return
	}
	r.BackgroundResolved = assetID
}

// recordBackgroundFallback records the first plate the policy had to skip so a
// job never reports a green background as if the preferred plate were used.
func (r *preflightReport) recordBackgroundFallback(from, to string) {
	if r == nil || r.BackgroundFallbackFrom != "" {
		return
	}
	r.BackgroundFallbackFrom = from
}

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
		windows := req.Windows
		if len(windows) == 0 && req.DurationMS > 0 {
			windows = []scriptpkg.ClipRequirementWindow{{StartMS: req.StartMS, DurationMS: req.DurationMS}}
		}
		if len(windows) == 0 {
			windows = []scriptpkg.ClipRequirementWindow{{}}
		}
		for _, window := range windows {
			for _, language := range languages {
				var err error
				if windowed, ok := h.preflightSubtitles.(scriptgen.ClipWindowSubtitleProber); ok && window.DurationMS > 0 {
					err = windowed.ProbeClipSubtitleWindow(ctx, req.ClipID, language, window.StartMS, window.StartMS+window.DurationMS)
				} else {
					err = h.preflightSubtitles.ProbeClipSubtitle(ctx, req.ClipID, language)
				}
				if err == nil {
					continue
				}
				if i < len(checks) {
					where := window.SceneID
					if where != "" {
						err = fmt.Errorf("scene %s: %w", where, err)
					}
					checks[i].Problems = append(checks[i].Problems, err.Error())
					checks[i].OK = false
				} else {
					report.Errors = append(report.Errors, "asset "+req.ClipID+": "+err.Error())
				}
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
		DeferredChecks: []deferredPreflightCheck{
			{Check: "binding degli overlay", Requires: "piano overlay prodotto dopo il testo delle scene"},
			{Check: "profilo avcC canonico sui byte", Requires: "misura dei byte del render (ticket 05)"},
			{Check: "durata dell'audio certificato contro la timeline", Requires: "audio TTS certificato della run"},
		},
	}
}
