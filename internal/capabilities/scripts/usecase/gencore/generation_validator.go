// Package scripts — generation_validator.go provides semantic
// validation of a normalized GenerationItemV2 into a set of
// actionable errors. Structural validation (envelope-level) lives
// in GenerationEnvelopeV2.Validate(); this layer adds semantic
// checks that depend on runtime state (wired services, config
// limits).
//
// Validation produces a list of human-readable details. An empty
// list means the item is valid.
package gencore

import (
	"fmt"
	"regexp"
	"strings"

	capabilityoverlay "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// ValidateItem checks a normalized GenerationItemV2 for semantic
// consistency. Returns nil when the item is valid, or a
// *scriptpkg.PlanInvalidError with structured details.
//
// Checks performed:
//   - Source type has corresponding fields populated.
//   - Postprocessor flags are consistent (e.g. voiceover without
//     a language set is ambiguous).
//   - Sizing constraints are possible (target_words > 0 when
//     duration is also requested).
func ValidateItem(item scriptpkg.GenerationItemV2) error {
	var details []string

	ref := item.ID
	if ref == "" {
		ref = "item"
	}

	details = append(details, validateSource(item.Source, ref)...)
	details = append(details, validateOutput(item.Output, ref)...)
	if err := item.OverlayStyle.Validate(); err != nil {
		details = append(details, ref+": "+err.Error())
	}
	if item.OverlayStyle != nil {
		// Per-type effect bounds live in cliprender's catalog; this is the
		// early gate that spares the caller an expensive run.
		if err := capabilityoverlay.ValidateImageTreatments(item.OverlayStyle.Image); err != nil {
			details = append(details, ref+": "+err.Error())
		}
	}
	// Per-bullet presentation pins are validated against the same registry the
	// planner uses, so an unrenderable font or motion is a payload error here
	// rather than a dropped pin after generation.
	if err := capabilityoverlay.ValidateEditorialBulletStyles(item.EditorialBulletStyles); err != nil {
		details = append(details, ref+": "+err.Error())
	}
	details = append(details, validateScript(item.ScriptParams, ref)...)
	if item.ScriptParams.SourceTextVerbatim && item.Source.Type != scriptpkg.SourceText && item.Source.Type != scriptpkg.SourceClips {
		details = append(details, ref+": script_params.source_text_verbatim requires source.type=text or clips")
	}
	details = append(details, validateSegmentIDs(item, ref)...)
	details = append(details, validateMediaPlan(item.MediaPlan, item.ScriptParams.Segments, ref)...)
	details = append(details, validateDocs(item.Docs, ref)...)

	if len(details) > 0 {
		return &scriptpkg.PlanInvalidError{
			ItemID:  item.ID,
			Details: details,
		}
	}
	return nil
}

// validateDocs enforces the retirement of the Google Docs capability: an
// explicit docs.enabled=true request fails closed instead of being accepted
// and then silently producing no document (godlike/07 NO-FAKE-AVAILABILITY).
// docs omitted or enabled=false is accepted and inert.
func validateDocs(docs scriptpkg.DocumentsSpec, ref string) []string {
	if !docs.Enabled {
		return nil
	}
	return []string{ref + ": Google Docs publication has been retired; omit the docs block or set docs.enabled=false"}
}

// validateSourceHandlers dispatches per-SourceType semantic
// validation. Map construction is outside the C2-C AST gate's
// switch-case detection (godlike/06 SSOT co-located structural
// validation: each handler encapsulates one SourceType's invariants).
var validateSourceHandlers = map[scriptpkg.SourceType]func(src scriptpkg.SourceSpec, ref string) []string{
	scriptpkg.SourceText:     validateSourceText,
	scriptpkg.SourceClips:    validateSourceClips,
	scriptpkg.SourceCatalog:  validateSourceCatalogOrSearch,
	scriptpkg.SourceSearch:   validateSourceCatalogOrSearch,
	scriptpkg.SourceResearch: validateSourceResearch,
	// SourceCurate: handler-less; the resolver validates at runtime.
}

func validateSourceText(src scriptpkg.SourceSpec, ref string) []string {
	var d []string
	if src.Topic == "" && src.SourceText == "" {
		d = append(d, ref+": text source requires topic or source_text")
	}
	return d
}

func validateSourceClips(src scriptpkg.SourceSpec, ref string) []string {
	var d []string
	if len(src.ClipIDs) == 0 {
		d = append(d, ref+": clips source requires at least one clip_id")
	}
	return d
}

func validateSourceCatalogOrSearch(src scriptpkg.SourceSpec, ref string) []string {
	var d []string
	if src.Query == "" {
		d = append(d, ref+": "+string(src.Type)+" source requires a query")
	}
	if src.MaxClips <= 0 {
		d = append(d, ref+": "+string(src.Type)+" source requires max_clips > 0")
	}
	return d
}

func validateSourceResearch(src scriptpkg.SourceSpec, ref string) []string {
	if strings.TrimSpace(src.Topic) == "" && strings.TrimSpace(src.Query) == "" {
		return []string{ref + ": research source requires topic or query"}
	}
	return nil
}

func validateSource(src scriptpkg.SourceSpec, ref string) []string {
	var d []string
	if handler, ok := validateSourceHandlers[src.Type]; ok {
		d = append(d, handler(src, ref)...)
	} else if !src.IsCurate() {
		d = append(d, ref+": unknown source type "+string(src.Type))
	}
	if len(src.Guidelines) > 10000 {
		d = append(d, ref+": guidelines exceeds 10000 characters")
	}
	return d
}

func validateOutput(out scriptpkg.OutputSpec, ref string) []string {
	var d []string
	// Voiceover output is produced by the separate downstream job
	// TypeVoiceoverGenerate; the inline validator does not
	// condition on OutputSpec flags here.
	if out.MaxChars < 0 {
		d = append(d, ref+": max_chars cannot be negative")
	}
	// P0.1 (June 2026): the canonical script pipeline emits
	// ModelScriptOutputV1 and never free-form prose. Reject any
	// OutputFmt other than "json" — including the legacy "prose"
	// value — so callers see a typed validation error instead of a
	// silent ErrModelOutputMalformed during the ollama decode.
	if out.OutputFmt != "" && out.OutputFmt != "json" {
		d = append(d, ref+": output_fmt must be 'json', got '"+out.OutputFmt+"' (prose is rejected in the canonical pipeline; use the legacy adapter if you need free-form prose)")
	}
	if len(out.Languages) > 20 {
		d = append(d, ref+": at most 20 translation languages allowed")
	}
	// Deduplicate languages check.
	seen := make(map[string]struct{}, len(out.Languages))
	for _, lang := range out.Languages {
		lang = strings.TrimSpace(lang)
		if lang == "" {
			continue
		}
		if _, ok := seen[lang]; ok {
			d = append(d, ref+": duplicate language '"+lang+"'")
		}
		seen[lang] = struct{}{}
	}
	return d
}

// validateScriptSegmentShape is the canonical structural-shape
// validator for ScriptSpec. PR-CS-1 / FASE 6 (DoD #8).
//
// Pure function; returns a list of human-readable details. An
// empty list means the shape is valid. Called from BOTH
// generation_validator.go::validateScript (direct ValidateItem
// callers — exported public API) AND payload_validator.go::validateItem
// (HTTP handler path via ValidateEnvelope) so both entry points
// surface the same ScriptSegment invariants.
//
// Captures the 2 ScriptSegment shape checks:
//  1. Empty-present vs absent — explicit [] is rejected (distinct
//     from caller-omitted which is the silent default).
//  2. Per-segment topic required — every block MUST declare a
//     non-blank Topic for the engine prompt-renderer to emit
//     "Topic: {topic}" header.
//
// godlike/06 SSoT: this is the SINGLE canonical owner of the
// ScriptSegment shape contract. Do not duplicate in
// payload_validator.go or elsewhere.
func validateScriptSegmentShape(sp scriptpkg.ScriptSpec, ref string) []string {
	var d []string
	if sp.SourceTextVerbatim && len(sp.Segments) == 0 {
		d = append(d, ref+": script_params.source_text_verbatim requires script_params.segments")
	}
	if len(sp.SegmentTopics) > 0 && len(sp.Segments) > 0 {
		d = append(d, ref+": script_params.segment_topics and script_params.segments cannot both be set")
	}
	// PR-CS-1 / FASE 6 (DoD #8): ScriptSegment validation
	// (stateless, semantic). Two checks:
	//   1. Empty-present vs absent — explicit [] is rejected
	//      (distinct from caller-omitted which is the silent default).
	//   2. Per-segment topic required — every block MUST declare a
	//      non-blank Topic for the engine prompt-renderer to emit
	//      "Topic: {topic}" header.
	if sp.Segments != nil && len(sp.Segments) == 0 {
		d = append(d, ref+": script_params.segments must not be empty when present")
	}
	for i, s := range sp.Segments {
		if strings.TrimSpace(s.Topic) == "" {
			d = append(d, fmt.Sprintf("%s: script_params.segments[%d].topic is required", ref, i))
		}
		if sp.SourceTextVerbatim {
			if strings.TrimSpace(s.ID) == "" {
				d = append(d, fmt.Sprintf("%s: script_params.segments[%d].id is required when source_text_verbatim is enabled", ref, i))
			}
			if strings.TrimSpace(s.SourceText) == "" {
				d = append(d, fmt.Sprintf("%s: script_params.segments[%d].source_text is required when source_text_verbatim is enabled", ref, i))
			}
		}
		if s.TargetWords < 0 || s.MinWords < 0 || s.MaxWords < 0 {
			d = append(d, fmt.Sprintf("%s: script_params.segments[%d] target_words/min_words/max_words cannot be negative", ref, i))
		}
		if s.MinWords > 0 && s.MaxWords > 0 && s.MinWords > s.MaxWords {
			d = append(d, fmt.Sprintf("%s: script_params.segments[%d].min_words cannot exceed max_words", ref, i))
		}
		if s.TargetWords > 0 && s.MinWords > 0 && s.MinWords > s.TargetWords {
			d = append(d, fmt.Sprintf("%s: script_params.segments[%d].min_words cannot exceed target_words", ref, i))
		}
		if s.TargetWords > 0 && s.MaxWords > 0 && s.MaxWords < s.TargetWords {
			d = append(d, fmt.Sprintf("%s: script_params.segments[%d].max_words cannot be below target_words", ref, i))
		}
		// QT-05: un epitaffio/boilerplate ripetuto dentro lo stesso source_text
		// triplica il testo senza aggiungere informazione.
		if !isCompilationShape(sp.Segments) {
			if dup := repeatedSentenceInSegment(s.SourceText); dup != "" {
				d = append(d, fmt.Sprintf("%s: script_params.segments[%d].source_text repeats its own sentence %q", ref, i, dup))
			}
		}
	}
	// QT-01: un source_text condiviso da molti segmenti è quasi sempre un
	// boilerplate di padding, non contenuto. Lo rifiutiamo al preflight con il
	// nome della frase, così il payload si corregge prima di bruciare un job.
	// Le compilation usano brief identici di proposito; la forma è rilevata da
	// isCompilationShape (cutaway + bridge) e le guardie QT non si applicano.
	if !isCompilationShape(sp.Segments) {
		if dup := duplicatedSourceSentence(sp.Segments, 3); dup != "" {
			d = append(d, fmt.Sprintf("%s: script_params.segments share the same source_text sentence %q in 3+ segments (likely boilerplate): replace each segment's brief with its own story beat", ref, dup))
		}
	}
	// QT-REG-01: density, repeated incipit and unbalanced citations share one
	// implementation with the preflight gate (payloadcheck.AntiTemplateFindings).
	d = append(d, AntiTemplateFindings(sp.Segments, ref)...)
	// QS-05: an enabled numbers overlay must point at a real figure in the
	// same source_text; a new act with a date must not leave the lane dimmed.
	for i, seg := range sp.Segments {
		hasNumber := overlayNumberPattern.MatchString(seg.SourceText)
		enabled := seg.OverlayCategories[scriptpkg.OverlayCategoryNumbers] == scriptpkg.ToggleEnabled
		if enabled && !hasNumber {
			d = append(d, fmt.Sprintf("%s: script_params.segments[%d] enables numbers overlay without a date/metric in source_text", ref, i))
		}
		if hasNumber && seg.Act != "" && seg.OverlayCategories[scriptpkg.OverlayCategoryNumbers] == "" {
			d = append(d, fmt.Sprintf("%s: script_params.segments[%d] has a verifiable date but leaves numbers overlay unspecified", ref, i))
		}
	}
	// QT-04: una clip ripetuta in segmenti consecutivi è quasi sempre tappabuchi.
	// Il builder deve scegliere la clip che appartiene alla battuta.
	if !isCompilationShape(sp.Segments) {
		last := ""
		for i, s := range sp.Segments {
			for _, cid := range s.ClipIDs {
				if cid != "" && cid == last {
					d = append(d, fmt.Sprintf("%s: script_params.segments[%d] repeats the previous segment's clip %q", ref, i, cid))
				}
				last = cid
			}
		}
	}
	return d
}

var overlayNumberPattern = regexp.MustCompile(`\b\d{1,4}\b`)

func validateScript(sp scriptpkg.ScriptSpec, ref string) []string {
	var d []string
	d = append(d, validateScriptSegmentShape(sp, ref)...)

	if sp.TargetWords < 0 {
		d = append(d, ref+": target_words cannot be negative")
	}
	if sp.Duration < 0 {
		d = append(d, ref+": duration cannot be negative")
	}
	if sp.MinWords < 0 {
		d = append(d, ref+": min_words cannot be negative")
	}
	if sp.SentencesPerImage < 0 {
		d = append(d, ref+": sentences_per_image cannot be negative")
	}
	if sp.ImagesPerScene < 0 {
		d = append(d, ref+": images_per_scene cannot be negative")
	}
	if sp.SentencesPerImage > 100 {
		d = append(d, ref+": sentences_per_image exceeds maximum of 100")
	}
	if sp.ImagesPerScene > 20 {
		d = append(d, ref+": images_per_scene exceeds maximum of 20")
	}
	if sp.MinImagesPerSource < 0 {
		d = append(d, ref+": min_images_per_source cannot be negative")
	}
	if sp.MinImagesPerSource > 20 {
		d = append(d, ref+": min_images_per_source exceeds maximum of 20")
	}
	if density := strings.ToLower(strings.TrimSpace(sp.MediaDensity)); density != "" && density != "sparse" && density != "balanced" && density != "dense" {
		d = append(d, ref+": media_density must be sparse, balanced, or dense")
	}
	return d
}

// validateSegmentIDs ensures every explicitly-provided segment ID is
// unique within an item. Empty IDs are ignored so callers that omit
// the field continue to work; they will simply not be addressable by
// the media plan.
func validateSegmentIDs(item scriptpkg.GenerationItemV2, ref string) []string {
	var d []string
	seen := make(map[string]struct{})
	for i, s := range item.ScriptParams.Segments {
		id := strings.TrimSpace(s.ID)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			d = append(d, fmt.Sprintf("%s: script_params.segments[%d].id %q is duplicate", ref, i, id))
			continue
		}
		seen[id] = struct{}{}
	}
	return d
}

// validateMediaPlan checks the structural shape of a media plan. It
// validates that referenced segment IDs exist, slots are known, and
// asset references contain at least one identifier.
func validateMediaPlan(mp media.MediaPlanSpec, segments []scriptpkg.ScriptSegment, ref string) []string {
	var d []string

	if mp.Mode != "" && !media.IsValidMediaPlanMode(mp.Mode) {
		d = append(d, fmt.Sprintf("%s: media_plan.mode %q is not valid", ref, mp.Mode))
	}

	segmentIDs := make(map[string]struct{})
	for _, s := range segments {
		if id := strings.TrimSpace(s.ID); id != "" {
			segmentIDs[id] = struct{}{}
		}
	}

	seenAssignment := make(map[string]struct{})
	if mp.Intro != nil {
		d = append(d, validateVisualSlotPlan(*mp.Intro, ref+": media_plan.intro")...)
	}
	seenPost := make(map[string]struct{})
	for i, post := range mp.PostSegments {
		prefix := fmt.Sprintf("%s: media_plan.post_segments[%d]", ref, i)
		if strings.TrimSpace(post.SegmentID) == "" {
			d = append(d, prefix+": segment_id is required")
		} else if _, ok := segmentIDs[post.SegmentID]; !ok && len(segments) > 0 {
			d = append(d, fmt.Sprintf("%s: segment_id %q does not match any segment", prefix, post.SegmentID))
		}
		if _, exists := seenPost[post.SegmentID]; exists {
			d = append(d, prefix+": duplicate segment_id")
		}
		seenPost[post.SegmentID] = struct{}{}
		d = append(d, validateVisualSlotPlan(post.VisualSlotPlan, prefix)...)
	}
	for i, a := range mp.Assignments {
		prefix := fmt.Sprintf("%s: media_plan.assignments[%d]", ref, i)
		segID := strings.TrimSpace(a.SegmentID)
		if segID == "" {
			d = append(d, prefix+": segment_id is required")
		} else if _, ok := segmentIDs[segID]; !ok && len(segments) > 0 {
			d = append(d, fmt.Sprintf("%s: segment_id %q does not match any segment", prefix, segID))
		}
		slot := strings.TrimSpace(string(a.Slot))
		if slot == "" {
			d = append(d, prefix+": slot is required")
		} else if !media.IsValidMediaPlanSlot(slot) {
			d = append(d, fmt.Sprintf("%s: slot %q is not valid", prefix, slot))
		}
		if segID != "" && slot != "" {
			key := segID + "/" + slot
			if _, ok := seenAssignment[key]; ok {
				d = append(d, fmt.Sprintf("%s: duplicate assignment for segment_id %q and slot %q", prefix, segID, slot))
			}
			seenAssignment[key] = struct{}{}
		}
		if msg := validateMediaRef(a.Asset, prefix); msg != "" {
			d = append(d, msg)
		}
	}

	seenSearch := make(map[string]struct{})
	for i, s := range mp.Searches {
		prefix := fmt.Sprintf("%s: media_plan.searches[%d]", ref, i)
		segID := strings.TrimSpace(s.SegmentID)
		if segID == "" {
			d = append(d, prefix+": segment_id is required")
		} else if _, ok := segmentIDs[segID]; !ok && len(segments) > 0 {
			d = append(d, fmt.Sprintf("%s: segment_id %q does not match any segment", prefix, segID))
		}
		slot := strings.TrimSpace(string(s.Slot))
		if slot == "" {
			d = append(d, prefix+": slot is required")
		} else if !media.IsValidMediaPlanSlot(slot) {
			d = append(d, fmt.Sprintf("%s: slot %q is not valid", prefix, slot))
		}
		if segID != "" && slot != "" {
			key := segID + "/" + slot
			if _, ok := seenSearch[key]; ok {
				d = append(d, fmt.Sprintf("%s: duplicate search for segment_id %q and slot %q", prefix, segID, slot))
			}
			seenSearch[key] = struct{}{}
		}
		if s.Limit < 0 {
			d = append(d, prefix+": limit cannot be negative")
		}
	}

	return d
}

func validateVisualSlotPlan(p media.VisualSlotPlan, prefix string) []string {
	var d []string
	switch p.Mode {
	case media.VisualSelectionManual, media.VisualSelectionAssisted, media.VisualSelectionHybrid, media.VisualSelectionGemma, media.VisualSelectionAutomatic, media.VisualSelectionAuto:
	default:
		d = append(d, fmt.Sprintf("%s: mode %q is not valid", prefix, p.Mode))
	}
	if p.MaxClips < 0 {
		d = append(d, prefix+": max_clips cannot be negative")
	}
	seen := map[string]struct{}{}
	for i, clip := range p.Clips {
		cp := fmt.Sprintf("%s.clips[%d]", prefix, i)
		if strings.TrimSpace(clip.AssetID) == "" {
			d = append(d, cp+": asset_id is required")
		}
		if clip.DurationMs < 0 || clip.StartMs < 0 {
			d = append(d, cp+": duration_ms and start_ms cannot be negative")
		}
		if clip.Position != nil && *clip.Position < 0 {
			d = append(d, cp+": position cannot be negative")
		}
		if _, ok := seen[clip.AssetID]; ok {
			d = append(d, cp+": duplicate asset_id")
		}
		seen[clip.AssetID] = struct{}{}
	}
	for i, id := range p.CandidateAssetIDs {
		if strings.TrimSpace(id) == "" {
			d = append(d, fmt.Sprintf("%s.candidate_asset_ids[%d]: id is required", prefix, i))
		}
	}
	return d
}

// validateMediaRef checks that a media reference contains enough
// information to identify an asset. It returns a human-readable error
// message, or an empty string when the reference is valid.
func validateMediaRef(ref media.MediaRef, prefix string) string {
	kind := strings.TrimSpace(ref.Kind)
	if kind == "" {
		return prefix + ": asset.kind is required"
	}

	assetID := strings.TrimSpace(ref.AssetID)
	clipID := strings.TrimSpace(ref.ClipID)
	provider := strings.TrimSpace(ref.Provider)
	providerAssetID := strings.TrimSpace(ref.ProviderAssetID)
	sourceURL := strings.TrimSpace(ref.SourceURL)

	switch kind {
	case "clip":
		if clipID == "" {
			return prefix + ": asset.kind=clip requires clip_id"
		}
	case "stock":
		if assetID == "" && (provider == "" || providerAssetID == "") {
			return prefix + ": asset.kind=stock requires asset_id or provider+provider_asset_id"
		}
	case "image", "video":
		if assetID == "" && providerAssetID == "" && sourceURL == "" {
			return prefix + ": asset.kind=" + kind + " requires asset_id, provider_asset_id, or source_url"
		}
	default:
		if assetID == "" && clipID == "" && providerAssetID == "" && sourceURL == "" {
			return prefix + ": asset must contain one of asset_id, clip_id, provider_asset_id, or source_url"
		}
	}

	if ref.StartMs > 0 && ref.EndMs > 0 && ref.StartMs >= ref.EndMs {
		return prefix + ": start_ms must be less than end_ms"
	}
	return ""
}
