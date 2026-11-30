package usecase

import (
	"fmt"
	"strings"

	asset "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/pkg/urlutil"
)

func canonicalClipDriveLink(clip *asset.Asset) string {
	if clip == nil {
		return ""
	}
	fileID := strings.TrimSpace(clip.DriveFileID())
	if link := strings.TrimSpace(clip.DriveLink()); link != "" {
		if strings.HasPrefix(link, "http://") || strings.HasPrefix(link, "https://") {
			return link
		}
		// Some live catalog rows expose the Drive file ID in the legacy
		// drive_link field. Normalize that representation below.
		if fileID != "" {
			return urlutil.DriveFileURL(fileID)
		}
		return urlutil.DriveFileURL(link)
	}
	// The location projection can prove a Drive copy exists even when older
	// media_assets rows omitted metadata.drive_link. The Drive file ID is the
	// location identity, so derive the canonical share URL from it instead of
	// dropping a reachable clip at the final-job resolver boundary.
	return urlutil.DriveFileURL(fileID)
}

// appendClipSourceText writes the legacy technical per-clip source
// text block used for provenance and compatibility consumers.
func (c *ClipSourceBuilder) appendClipSourceText(w *strings.Builder, id string, clip *asset.Asset, transcript, metadataText string) {
	fmt.Fprintf(w, "CLIP %s: %s\n", id, clipDisplayName(clip, id))
	if searchText := strings.TrimSpace(clip.SearchText); searchText != "" {
		fmt.Fprintf(w, "  Description: %s\n", searchText)
	} else if desc := strings.TrimSpace(clip.GetMetadataString("description")); desc != "" {
		fmt.Fprintf(w, "  Description: %s\n", desc)
	} else if metadataText = strings.TrimSpace(metadataText); metadataText != "" {
		fmt.Fprintf(w, "  Description: %s\n", metadataText)
	}
	if transcript != "" {
		excerpt := truncateExcerpt(transcript, excerptMaxRunes)
		fmt.Fprintf(w, "  Transcript: %s\n", excerpt)
	}
	if len(clip.Tags) > 0 {
		fmt.Fprintf(w, "  Tags: %s\n", strings.Join(clip.Tags, ", "))
	}
	w.WriteString("\n")
}

// appendNarrativeClipText writes the model-facing per-clip
// evidence block. The projection is intentionally narration-only:
// no clip IDs, Drive links, tags or source URLs.
//
// PR-PY-CLIPS-CORRETTE-TRADOTTE Fase 4 (July 2026): the
// transcript string is PRE-RESOLVED by the caller (the main
// per-clip loop calls resolveTranscript exactly once and
// threads the result through). This method does NOT call
// resolveTranscript itself.
func (c *ClipSourceBuilder) appendNarrativeClipText(w *strings.Builder, position int, clip *asset.Asset, transcript string) {
	if w == nil || clip == nil {
		return
	}
	view := buildModelClipView(position, clip, transcript)
	fmt.Fprintf(w, "NARRATIVE EVIDENCE %d\n", position+1)
	fmt.Fprintf(w, "Ref: %s\n", view.Ref)
	if title := strings.TrimSpace(view.VisualSummary); title != "" {
		fmt.Fprintf(w, "VisualSummary: %s\n", title)
	}
	if desc := strings.TrimSpace(view.Description); desc != "" {
		fmt.Fprintf(w, "Description: %s\n", desc)
	}
	if transcript := strings.TrimSpace(view.Transcript); transcript != "" {
		fmt.Fprintf(w, "Transcript: %s\n", transcript)
	}
	fmt.Fprintf(w, "DurationMs: %d\n", view.DurationMs)
	w.WriteString("\n")
}

// resolveClipEvidence resolves the canonical evidence document for a clip
// through asset.ResolveEvidence (the single evidence-precedence SSOT). The
// transcript is the pre-resolved TextTrack string threaded by the caller;
// the four metadata tiers are read straight from the asset row. search_text
// and the caller-supplied metadataText fallback are intentionally NOT part
// of the precedence (strict 5-source contract).
func resolveClipEvidence(clip *asset.Asset, transcript string) asset.EvidenceDocument {
	if clip == nil {
		return asset.EvidenceDocument{}
	}
	return asset.ResolveEvidence(asset.EvidenceInput{
		AssetID:         clip.ID,
		Transcript:      transcript,
		SemanticSummary: clip.GetMetadataString("semantic_summary"),
		VisualSummary:   clip.GetMetadataString("visual_summary"),
		Summary:         clip.GetMetadataString("summary"),
		Description:     clip.GetMetadataString("description"),
	})
}

func buildModelClipView(position int, clip *asset.Asset, transcript string) scriptpkg.ModelClipView {
	view := scriptpkg.ModelClipView{
		Ref:        fmt.Sprintf("clip_%d", position+1),
		Transcript: truncateExcerpt(strings.TrimSpace(transcript), excerptMaxRunes),
		DurationMs: parseMetadataMs(clip.GetMetadataString("duration_ms")),
	}
	if view.DurationMs <= 0 {
		startMs := parseMetadataMs(clip.GetMetadataString("start_ms"))
		endMs := parseMetadataMs(clip.GetMetadataString("end_ms"))
		if endMs > startMs {
			view.DurationMs = endMs - startMs
		}
	}
	// The model-facing grounding text is resolved exactly once through
	// the canonical EvidenceResolver (single precedence SSOT) — no
	// per-consumer search_text / metadataText fallback chain.
	view.Description = resolveClipEvidence(clip, transcript).Text
	if title := strings.TrimSpace(clipDisplayName(clip, "")); title != "" {
		view.VisualSummary = title
	} else {
		view.VisualSummary = view.Description
	}
	return view
}

// appendClipDetail populates the per-clip detail map with the
// primary evidence used for clip-native scene construction.
//
// PR-PY-CLIPS-CORRETTE-TRADOTTE Fase 4 (July 2026): the
// transcript string is PRE-RESOLVED by the caller.
func (c *ClipSourceBuilder) appendClipDetail(details map[string]scriptpkg.ClipDetail, id string, clip *asset.Asset, transcript string) {
	if details == nil || clip == nil || c == nil {
		return
	}
	// Primary evidence for clip-native scene construction is resolved
	// exactly once through the canonical EvidenceResolver.
	desc := resolveClipEvidence(clip, transcript).Text
	startMs, endMs := clipTimeline(clip)
	originStartMs := metadataMillis(clip, "start_ms")
	originEndMs := metadataMillis(clip, "end_ms")
	if startMs < 0 || endMs < 0 {
		// Zero/zero means no physical trim was certified yet. Origin timestamps
		// remain available in their dedicated provenance fields below.
		startMs, endMs = 0, 0
	}
	details[id] = scriptpkg.ClipDetail{
		Name:            clipDisplayName(clip, id),
		Description:     desc,
		Transcript:      transcript,
		Tags:            append([]string(nil), clip.Tags...),
		StartMs:         startMs,
		EndMs:           endMs,
		OriginStartMs:   originStartMs,
		OriginEndMs:     originEndMs,
		TotalDurationMs: clip.Duration.Milliseconds(),
		DriveLink:       canonicalClipDriveLink(clip),
		LocalPath:       strings.TrimSpace(clip.LocalPath()),
	}
}

// buildClipEvidence assembles the canonical *scriptpkg.ClipEvidence
// surface from the per-loop accumulators.
//
// PR-PY-CLIPS-CORRETTE-TRADOTTE Fase 4 (July 2026): takes the
// per-clip resolvedTracks map (keyed by canonical clip ID) and
// populates the 3 new fingerprint fields (LanguageCode,
// TextTrackVersion, TranscriptHash) from the FIRST non-nil
// track. godlike/07 minimum-blast-radius: the fingerprint is
// per-evidence, not per-clip; the "first" track is the
// canonical choice when multiple clips resolve (matches the
// existing per-evidence language convention).
func buildClipEvidence(
	canonicalIDs, clipNames []string,
	clipToCanonical map[string]string,
	clips []*asset.Asset,
	renderableIDs []string,
	excludedClips []scriptpkg.ExcludedClip,
	missingClipIDs []scriptpkg.MissingClipID,
	sourceText string,
	narrativeText string,
	clipDetails map[string]scriptpkg.ClipDetail,
	resolvedTracks map[string]*detail.TextTrack,
) *scriptpkg.ClipEvidence {
	clipDriveLinks := make(map[string]string, len(clips))
	for _, clip := range clips {
		if link := canonicalClipDriveLink(clip); link != "" {
			canonicalID := clipToCanonical[clip.ID]
			if canonicalID == "" {
				canonicalID = clip.ID
			}
			clipDriveLinks[canonicalID] = link
		}
	}

	clipNameMap := make(map[string]string, len(canonicalIDs))
	for i, id := range canonicalIDs {
		if i < len(clipNames) && clipNames[i] != "" {
			clipNameMap[id] = clipNames[i]
		}
	}

	// PR-PY-CLIPS-CORRETTE-TRADOTTE Fase 4 (July 2026): populate
	// the 3 new fingerprint fields from the FIRST non-nil
	// resolved track. When no track is available (legacy
	// path, missing-track path, mixed-with-no-ready), the
	// fields are left empty (the per-evidence fingerprint
	// inherits the per-clip fingerprint only when at least
	// one clip has a READY track).
	var lang, version, hash string
	clipTranscriptHashes := make([]string, 0, len(canonicalIDs))
	for _, id := range canonicalIDs {
		if t, ok := resolvedTracks[id]; ok && t != nil {
			clipTranscriptHashes = append(clipTranscriptHashes, t.TextHash)
			lang = t.LanguageCode
			version = t.SourceVersion
			hash = t.TextHash
			break
		}
	}

	ev := &scriptpkg.ClipEvidence{
		AcceptedClipIDs:      canonicalIDs,
		RenderableClipIDs:    renderableIDs,
		ClipCount:            len(canonicalIDs),
		AssembledText:        sourceText,
		NarrativeText:        narrativeText,
		DriveLinks:           clipDriveLinks,
		ClipNames:            clipNameMap,
		Excluded:             excludedClips,
		MissingClipIDs:       missingClipIDs,
		ClipTranscriptHashes: clipTranscriptHashes,
		ClipDetails:          clipDetails,
		LanguageCode:         lang,
		TextTrackVersion:     version,
		TranscriptHash:       hash,
	}
	if len(ev.MissingClipIDs) == 0 {
		ev.MissingClipIDs = nil
	}
	if len(ev.Excluded) == 0 {
		ev.Excluded = nil
	}
	if len(ev.RenderableClipIDs) == 0 {
		ev.RenderableClipIDs = nil
	}
	return ev
}
