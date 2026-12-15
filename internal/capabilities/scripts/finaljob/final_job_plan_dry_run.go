package finaljob

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	kerneljob "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

// final_job_plan_dry_run.go answers ONE question before anything is submitted:
// would the Master be able to materialize this exact compiled plan?
//
// Ticket 07 measured 34 of 106 script.generate jobs dying in
// PUBLISHING_DOCUMENTS for causes that were already decided by the document the
// Producer had in hand: an asset the Master cannot locate, a source window
// longer than the bytes, a track that does not cover the audio grid, a binding
// that names an asset the plan does not carry. The compiler's seal step proves
// the plan is internally consistent; it cannot see the runtime asset list that
// travels beside the plan. This dry-run joins the two BEFORE the hand-off:
//
//   - no renderer, no TTS, no GPU, no network: it reads two in-memory documents;
//   - it reuses the runtime validators (FinalJobValidateVideoCoverage,
//     ValidateFinalJobPlanBindingRules) instead of re-deriving their rules, so a
//     green dry-run can never disagree with the seal that produced the plan;
//   - it reports stable codes, because an operator needs to know WHICH class of
//     failure this is without reading the whole sentence.
//
// Deliberately NOT here: anything the document cannot prove. Byte-level avcC
// canonicality (ticket 05) and Drive subfolder uniqueness (ticket 12) need
// facts the plan does not carry; they are reported as unverified instead of
// being guessed, and the caller lists them as deferred.
const (
	DryRunCodePlanShape       = "PLAN_SHAPE_INVALID"
	DryRunCodeFrameGrid       = "FRAME_GRID_OVERFLOW"
	DryRunCodeBinding         = "MANIFEST_BINDING_NOT_EXACT"
	DryRunCodeAssetMissing    = "MASTER_ASSET_NOT_FOUND"
	DryRunCodeAssetDuplicate  = "MASTER_ASSET_DUPLICATE_ID"
	DryRunCodeAssetLocator    = "MASTER_ASSET_LOCATOR_MISSING"
	DryRunCodeAssetSHA        = "MASTER_ASSET_SHA_MISMATCH"
	DryRunCodeAssetSize       = "MASTER_ASSET_SIZE_MISSING"
	DryRunCodeSourceWindow    = "SOURCE_WINDOW_BEYOND_ASSET"
	DryRunCodeSegmentShape    = "SEGMENT_SHAPE_INVALID"
	DryRunCodeCopyEligibility = "ASSET_NOT_COPY_ELIGIBLE"
	// DryRunCodeStockFrameGrid is the r14 divergence: a segment the Master
	// packet-copies whole cannot lean on the preparer's cloned trailing frame,
	// so its source window must span the exact frame grid. The seal cannot see
	// that distinction (the plan does not record stock vs prepared); the dry-run
	// can, because the runtime asset carries the role.
	DryRunCodeStockFrameGrid = "STOCK_SEGMENT_FRAME_SHORTFALL"
	// DryRunCodeOffGOPGrid is the r4 (2026-12-09) divergence: the preparer's
	// packet-copy lane only accepts a window that starts on the 2s keyframe
	// grid (finalJobWindowOnGOPGrid). A plan segment off that grid can only be
	// encoded, and local encode is forbidden — the run dies after voiceover.
	DryRunCodeOffGOPGrid = "SOURCE_WINDOW_OFF_GOP_GRID"
)

// finalJobGOPGridUS is the packet-copy keyframe grid (2s). It matches
// finalJobDelivery.KeyframeInterval and finalJobWindowOnGOPGrid; the dry-run
// test asserts the compiler and the preparer agree on it.
const finalJobGOPGridUS int64 = 2_000_000

// DryRunIssue is one concrete reason the hand-off would fail. Field names the
// asset, segment or track the operator has to fix; Message is the sentence.
type DryRunIssue struct {
	Code    string `json:"code"`
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (i DryRunIssue) String() string {
	if i.Field == "" {
		return i.Code + ": " + i.Message
	}
	return i.Code + " " + i.Field + ": " + i.Message
}

// DryRunReport is the verdict of one plan against one runtime asset list.
// Issues block the hand-off; Warnings are facts worth surfacing that a valid
// plan may legitimately carry (an undeclared copy_eligible, for example);
// Unverified lists the checks this document cannot decide.
type DryRunReport struct {
	Segments     int                 `json:"segments"`
	Assets       int                 `json:"assets"`
	Issues       []DryRunIssue       `json:"issues,omitempty"`
	Warnings     []DryRunIssue       `json:"warnings,omitempty"`
	Unverified   []string            `json:"unverified,omitempty"`
	Checks       []string            `json:"checks"`
	AssetDetails []DryRunAssetDetail `json:"asset_details,omitempty"`
}

// DryRunAssetDetail carries the four-state correlation for a plan asset that
// failed the offline hand-off check. Object store and worker states stay
// UNVERIFIED here because the dry-run performs no network I/O; the offline
// receipt (runtime payload) and plan binding are the two states it can prove.
type DryRunAssetDetail struct {
	AssetID     string                  `json:"asset_id"`
	SHA256      string                  `json:"sha256,omitempty"`
	Verdict     string                  `json:"verdict"`
	Responsible string                  `json:"responsible_component,omitempty"`
	States      []AssetCorrelationState `json:"states"`
}

// OK reports whether the plan can be handed off.
func (r DryRunReport) OK() bool { return len(r.Issues) == 0 }

func (r *DryRunReport) add(code, field, format string, args ...any) {
	r.Issues = append(r.Issues, DryRunIssue{Code: code, Field: field, Message: fmt.Sprintf(format, args...)})
}

func (r *DryRunReport) warn(code, field, format string, args ...any) {
	r.Warnings = append(r.Warnings, DryRunIssue{Code: code, Field: field, Message: fmt.Sprintf(format, args...)})
}

// Error turns the report into the single hand-off error. It keeps the codes and
// the named fields and stops after five issues: the operator fixes the first
// ones and re-runs, and an unbounded dump hides the cause.
func (r DryRunReport) Error() error {
	if r.OK() {
		return nil
	}
	limit := len(r.Issues)
	if limit > 5 {
		limit = 5
	}
	parts := make([]string, 0, limit+1)
	for _, issue := range r.Issues[:limit] {
		parts = append(parts, issue.String())
	}
	if rest := len(r.Issues) - limit; rest > 0 {
		parts = append(parts, fmt.Sprintf("… and %d more", rest))
	}
	return fmt.Errorf("final_job plan dry-run refused the hand-off: %s", strings.Join(parts, "; "))
}

// DryRunFinalJobPlan checks a sealed compiled plan against the runtime assets
// that would travel with it. It never mutates either document.
func DryRunFinalJobPlan(plan FinalJobCompiledPlan, runtimeAssets []kerneljob.RuntimeAssetV1) DryRunReport {
	report := DryRunReport{Checks: []string{
		"plan_shape", "frame_grid_coverage", "manifest_binding",
		"asset_locator", "asset_sha256", "asset_size", "source_window",
		"stock_frame_grid", "source_gop_grid",
	}}
	if plan.DurationUS <= 0 {
		report.add(DryRunCodePlanShape, "duration_us", "compiled plan has no positive duration")
		return report
	}
	if plan.Output.FPSNum <= 0 || plan.Output.FPSDen <= 0 {
		report.add(DryRunCodePlanShape, "output.fps", "compiled plan has an invalid frame rate %d/%d", plan.Output.FPSNum, plan.Output.FPSDen)
		return report
	}
	if len(plan.VideoTracks) == 0 {
		report.add(DryRunCodePlanShape, "video_tracks", "compiled plan carries no video track")
		return report
	}
	// Only a prepared scene fragment is copied window-for-window, so only it
	// must start on the packet-copy grid. A stock window is cut by the Master's
	// stock lane from the bound Drive source; an overlay artifact is a
	// pre-composed timeline whose windows are placed by the overlay lane. Both
	// ignore the Producer's 2s grid by design.
	gridExemptAssets := make(map[string]struct{}, len(runtimeAssets))
	for _, asset := range runtimeAssets {
		switch strings.ToLower(strings.TrimSpace(asset.Role)) {
		case "stock", "overlay", "overlay_timeline":
			gridExemptAssets[strings.TrimSpace(asset.AssetID)] = struct{}{}
		}
	}
	for index, track := range plan.VideoTracks {
		report.Segments += len(track.Segments)
		if len(track.Segments) == 0 {
			report.add(DryRunCodePlanShape, fmt.Sprintf("video_tracks[%d]", index), "video track has no segments")
		}
		for _, segment := range track.Segments {
			if _, exempt := gridExemptAssets[strings.TrimSpace(segment.AssetID)]; segment.StockPoolSlot || exempt {
				continue
			}
			if segment.SourceInUS%finalJobGOPGridUS != 0 {
				report.add(DryRunCodeOffGOPGrid, segment.SegmentID,
					"source_in_us=%d is not on the %dus packet-copy grid; SegmentPreparer would refuse it with LOCAL_ENCODE_FORBIDDEN/off_gop_grid",
					segment.SourceInUS, finalJobGOPGridUS)
			}
		}
	}
	report.Assets = len(plan.Assets)

	// Reuse the seal's own verdicts. They are cheap, and a dry-run that
	// re-implemented them would be a second source of truth about the plan.
	if err := FinalJobValidateVideoCoverage(plan); err != nil {
		report.add(DryRunCodeFrameGrid, "video_tracks", "%v", err)
	}
	if err := ValidateFinalJobPlanBindingRules(plan); err != nil {
		report.add(DryRunCodeBinding, "assets", "%v", err)
	}

	runtimeByID, runtimeBySHA := indexRuntimeAssets(runtimeAssets, &report)
	stockTransported := stockTransportedAssets(runtimeAssets)
	planByID := make(map[string]kerneljob.PlanAsset, len(plan.Assets))
	for _, asset := range plan.Assets {
		id := strings.TrimSpace(asset.AssetID)
		if id == "" {
			report.add(DryRunCodePlanShape, "assets", "plan asset with SHA %q has no asset_id", asset.SHA256)
			continue
		}
		if previous, seen := planByID[id]; seen && !strings.EqualFold(previous.SHA256, asset.SHA256) {
			report.add(DryRunCodeAssetDuplicate, id, "asset_id is declared twice with different SHA-256")
			continue
		}
		planByID[id] = asset
	}

	// One verdict per plan asset, in ID order so two runs print the same thing.
	ids := make([]string, 0, len(planByID))
	for id := range planByID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	durations := make(map[string]int64, len(ids))
	for _, id := range ids {
		asset := planByID[id]
		runtimeAsset, ok := runtimeByID[strings.ToLower(id)]
		if !ok && len(asset.SHA256) == 64 {
			runtimeAsset, ok = runtimeBySHA[strings.ToLower(asset.SHA256)]
		}
		if !ok {
			report.add(DryRunCodeAssetMissing, id, "the compiled plan binds this asset but the runtime payload does not carry it")
			report.AssetDetails = append(report.AssetDetails, dryRunAssetDetail(id, asset.SHA256, &AssetCorrelationReceipt{Found: false, AssetID: id, SHA256: asset.SHA256}, nil))
			continue
		}
		if len(asset.SHA256) != 64 {
			report.add(DryRunCodePlanShape, id, "plan asset has no SHA-256")
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(runtimeAsset.SHA256), asset.SHA256) {
			report.add(DryRunCodeAssetSHA, id, "runtime asset SHA-256 %q does not match the plan %q", runtimeAsset.SHA256, asset.SHA256)
			report.AssetDetails = append(report.AssetDetails, dryRunAssetDetail(id, asset.SHA256, &AssetCorrelationReceipt{Found: true, AssetID: runtimeAsset.AssetID, SHA256: runtimeAsset.SHA256}, &runtimeAsset))
			continue
		}
		if runtimeAsset.SizeBytes <= 0 {
			report.add(DryRunCodeAssetSize, id, "runtime asset declares no positive size, so the Master cannot certify the download")
		}
		if !finalJobRuntimeAssetHasLocator(runtimeAsset) {
			report.add(DryRunCodeAssetLocator, id, "runtime asset carries no Drive id, URL or source_uri: the Master would fall back to the asset bridge")
		}
		if duration := finalJobRuntimeAssetDurationUS(runtimeAsset, asset); duration > 0 {
			durations[id] = duration
		} else if strings.EqualFold(asset.Kind, "video") {
			report.Unverified = append(report.Unverified, fmt.Sprintf("asset %s declares no duration; its source windows are not bounds-checked", id))
		}
		if warnings := finalJobCopyEligibilityWarnings(id, runtimeAsset, asset); len(warnings) > 0 {
			report.Warnings = append(report.Warnings, warnings...)
		}
	}

	for trackIndex, track := range plan.VideoTracks {
		for segmentIndex, segment := range track.Segments {
			field := fmt.Sprintf("video_tracks[%d].segments[%d]", trackIndex, segmentIndex)
			if strings.TrimSpace(segment.SegmentID) != "" {
				field = fmt.Sprintf("%s (%s)", field, segment.SegmentID)
			}
			if segment.StockPoolSlot {
				continue
			}
			if segment.FrameCount <= 0 {
				report.add(DryRunCodeSegmentShape, field, "segment has no positive frame_count")
			}
			if segment.SourceDurationUS <= 0 {
				report.add(DryRunCodeSegmentShape, field, "segment has no positive source window")
				continue
			}
			// The seal already held this segment to the prepared rule. For a
			// stock placement the Master packet-copies the bytes whole, so the
			// one-cloned-frame tolerance the seal allowed is the divergence: the
			// window must cover the exact frame grid. Report ONLY the gap the
			// permissive rule let through, so one defect is never printed twice.
			// It runs before the duration lookup: the frame grid needs only the
			// fps, and an asset with no declared duration must not hide it.
			fpsNum, fpsDen := int64(plan.Output.FPSNum), int64(plan.Output.FPSDen)
			if fpsNum > 0 && fpsDen > 0 && stockTransported[strings.ToLower(strings.TrimSpace(segment.AssetID))] {
				strict := kerneljob.FrameDurationViolation(segment, trackIndex, segmentIndex, fpsNum, fpsDen, false)
				permissive := kerneljob.FrameDurationViolation(segment, trackIndex, segmentIndex, fpsNum, fpsDen, true)
				if strict != "" && permissive == "" {
					report.add(DryRunCodeStockFrameGrid, field, "%s: this asset is transported as stock and the Master packet-copies the segment whole, so the prepared-clip trailing-frame tolerance does not apply", strict)
				}
			}
			duration, known := durations[strings.TrimSpace(segment.AssetID)]
			if !known {
				continue
			}
			if end := segment.SourceInUS + segment.SourceDurationUS; end > duration {
				report.add(DryRunCodeSourceWindow, field, "source window ends at %dus but asset %s lasts %dus", end, segment.AssetID, duration)
			}
		}
	}
	return report
}

// dryRunAssetDetail projects the offline facts onto the four-state correlation
// so a MASTER_ASSET_NOT_FOUND issue names the component (producer receipt vs
// plan binding) instead of a bare "asset missing" line.
func dryRunAssetDetail(id, sha string, receipt *AssetCorrelationReceipt, runtimeAsset *kerneljob.RuntimeAssetV1) DryRunAssetDetail {
	input := AssetCorrelationInput{AssetID: id, SHA256: sha, Receipt: receipt}
	if runtimeAsset != nil {
		input.Registry = &AssetCorrelationRegistry{LookedUp: true, ByIDFound: true, BySHAFound: true, RegistryAssetID: runtimeAsset.AssetID, RegistrySHA256: runtimeAsset.SHA256}
	}
	correlation := DiagnoseFinalJobAsset(input)
	return DryRunAssetDetail{
		AssetID:     id,
		SHA256:      sha,
		Verdict:     correlation.Verdict,
		Responsible: correlation.ResponsibleComponent,
		States:      correlation.States,
	}
}

// stockTransportedAssets names the assets the Master copies rather than the
// Producer preparing: an explicit stock role, or a pool member. That fact lives
// only on the runtime asset list, which is why the frame-grid decision cannot
// live in the seal.
func stockTransportedAssets(assets []kerneljob.RuntimeAssetV1) map[string]bool {
	set := make(map[string]bool, len(assets))
	for _, asset := range assets {
		id := strings.ToLower(strings.TrimSpace(asset.AssetID))
		if id == "" {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(asset.Role), "stock") {
			set[id] = true
			continue
		}
		if raw, ok := asset.Additional["stock_pool_member"]; ok {
			var member bool
			if json.Unmarshal(raw, &member) == nil && member {
				set[id] = true
			}
		}
	}
	return set
}

// indexRuntimeAssets builds the two identities the alignment step can produce:
// the canonical id and the content SHA. A repeated id with a different SHA is a
// plan-level ambiguity the worker would resolve arbitrarily, so it blocks.
func indexRuntimeAssets(assets []kerneljob.RuntimeAssetV1, report *DryRunReport) (map[string]kerneljob.RuntimeAssetV1, map[string]kerneljob.RuntimeAssetV1) {
	byID := make(map[string]kerneljob.RuntimeAssetV1, len(assets))
	bySHA := make(map[string]kerneljob.RuntimeAssetV1, len(assets))
	seenSHA := make(map[string]string, len(assets))
	for _, asset := range assets {
		id := strings.ToLower(strings.TrimSpace(asset.AssetID))
		sha := strings.ToLower(strings.TrimSpace(asset.SHA256))
		if id != "" {
			if previous, exists := byID[id]; exists && !strings.EqualFold(previous.SHA256, sha) {
				report.add(DryRunCodeAssetDuplicate, asset.AssetID, "runtime assets repeat this id with different SHA-256")
			}
			byID[id] = asset
		}
		if len(sha) != 64 {
			continue
		}
		if previous, exists := seenSHA[sha]; exists && previous != id {
			report.warn(DryRunCodeAssetDuplicate, asset.AssetID, "same SHA-256 already carried by asset %q; the Master will cache one copy", previous)
		}
		seenSHA[sha] = id
		bySHA[sha] = asset
	}
	return byID, bySHA
}

// finalJobRuntimeAssetHasLocator reports whether the Master has a way to fetch
// the bytes. The deployed worker accepts a Drive id, a presigned URL or the
// canonical source_uri; the legacy asset bridge is what a missing locator
// degrades to, and it knows only the Producer's catalog.
func finalJobRuntimeAssetHasLocator(asset kerneljob.RuntimeAssetV1) bool {
	for _, value := range []string{asset.DriveFileID, asset.URL, asset.SourceURI} {
		if strings.TrimSpace(value) != "" {
			return true
		}
	}
	return false
}

// finalJobRuntimeAssetDurationUS prefers the duration the runtime payload
// declares (microseconds when certified, milliseconds when saved) and falls back
// to the plan asset. Zero means "not declared", never "infinite".
func finalJobRuntimeAssetDurationUS(asset kerneljob.RuntimeAssetV1, planAsset kerneljob.PlanAsset) int64 {
	if us := dryRunAdditionalInt64(asset, "duration_us"); us > 0 {
		return us
	}
	if ms := dryRunAdditionalInt64(asset, "duration_ms"); ms > 0 {
		return ms * 1000
	}
	return planAsset.DurationUS
}

// dryRunAdditionalInt64 reads one numeric fact out of the forward-compatible
// runtime metadata without claiming a type: an absent or malformed value is
// "not declared", never zero that a caller could mistake for a measurement.
func dryRunAdditionalInt64(asset kerneljob.RuntimeAssetV1, key string) int64 {
	raw, ok := asset.Additional[key]
	if !ok {
		return 0
	}
	var value int64
	if err := json.Unmarshal(raw, &value); err != nil {
		return 0
	}
	return value
}

// finalJobCopyEligibilityWarnings surfaces the codec fact the copy-only
// assembler depends on without inventing a verdict. When the runtime asset
// declares copy_eligible=false, the Master cannot packet-copy it; when it
// declares nothing, the dry-run cannot decide (ticket 05 owns canonicality).
func finalJobCopyEligibilityWarnings(id string, asset kerneljob.RuntimeAssetV1, planAsset kerneljob.PlanAsset) []DryRunIssue {
	if !strings.EqualFold(planAsset.Kind, "video") {
		return nil
	}
	raw, declared := asset.Additional["copy_eligible"]
	if !declared {
		return nil
	}
	var eligible bool
	if err := json.Unmarshal(raw, &eligible); err != nil {
		return nil
	}
	if eligible {
		return nil
	}
	return []DryRunIssue{{
		Code:  DryRunCodeCopyEligibility,
		Field: id,
		Message: "runtime asset declares copy_eligible=false but the compiled plan binds it as a video source; " +
			"the Master's copy-only assembler would re-encode or refuse it",
	}}
}
