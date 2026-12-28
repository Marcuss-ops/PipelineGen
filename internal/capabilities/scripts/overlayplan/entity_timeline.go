// Package scriptgeneration — entity_timeline.go derives the canonical
// EntityTimeline projection for a completed result: every entity occurrence
// the enrichment plane produced for a scene is anchored to the REAL word
// timing of the voiceover actually used (the SpeechTimingArtifact captured
// in the same synthesis stream as the audio) and mapped onto the final
// combined timeline via the scene's canonical offset.
//
// Entity repeat policy (explicit): ONCE_PER_SCENE. Each entity is projected
// as exactly ONE EntitySource per scene, anchored to its first verbatim
// mention; rendering the same person three times in thirty seconds is
// deliberately avoided. "Every mention" rendering is NOT part of this
// contract — the projection surface is the entity's first renderable
// occurrence, and consumers must not assume per-mention events.
//
// Entity candidates that cannot be grounded in the captured speech are
// omitted. A missing optional overlay must not fail an otherwise valid run,
// and no timestamp is fabricated for an unspoken candidate.
package overlayplan

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	capabilityentities "github.com/Marcuss-ops/PipelineGen/internal/capabilities/entities"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// CompileResultEntityTimeline derives the deterministic entity→timestamp
// projection for one language. It mirrors
// CompileResultPhraseTimings: per-scene inputs come from the scene's
// annotations (NLP output), the scene's voiceover word timing (the actual
// synthesis stream) and the scene's canonical timeline offset.
//
// Nil when no scene carries both annotations and word timing. Unspoken
// candidates are omitted individually and reported; matching candidates and
// other scenes remain in the projection.
func CompileResultEntityTimeline(ctx context.Context, aligner PhraseAligner, result *GenerateResult, language Language, reporters ...func(TimingProjectionSkip)) error {
	if result == nil || result.CanonicalTimeline == nil {
		return nil
	}
	// Canonicalize an unambiguous surname-only PERSON across the run before
	// aligning spoken entity sources. The same cleaned annotation then feeds
	// the timeline and the later Rust overlay request; the spoken text itself
	// is preserved byte-for-byte.
	DropSurnameOnlyAnnotationDuplicatesForLanguage(result.Scenes, language, result.SourceLanguage)
	resolved, err := overlayResolvedScenesFor(*result, language)
	if err != nil {
		return err
	}
	resolvedByID := make(map[string]ResolvedScene, len(resolved))
	var durationUS int64
	for _, scene := range resolved {
		resolvedByID[scene.ID] = scene
		if end := scene.TimelineStartUS + scene.DurationUS; end > durationUS {
			durationUS = end
		}
	}
	var scenes []capabilityentities.SceneInput
	for i := range result.Scenes {
		scene := &result.Scenes[i]
		annotations := annotationsForLanguage(*scene, language, result.SourceLanguage)
		if annotations == nil {
			continue
		}
		ref, ok := scene.Voiceover[language]
		if !ok || ref.Timing == nil {
			continue
		}
		text := strings.TrimSpace(scene.Text[language])
		if text == "" {
			continue
		}
		sources := EntitySourcesFromAnnotations(annotations, text)
		// BrainRust's selected entity-card candidates are the authoritative
		// semantic identities for visual production. Some legacy annotation
		// projections still split names such as "50 Cent" into a NUMBER span
		// and omit the PERSON. Restore only source-grounded person candidates
		// selected by BrainRust and scoped to this exact scene.
		sources = appendSemanticPersonCandidates(sources, result.SemanticConsolidation, scene.ID, text)
		sources = dropNumericFragmentsOverlappingEntities(sources)
		// A translated annotation can outlive the exact surface that produced
		// it (for example when the final translation is regenerated). Keep the
		// low-level projection available for compatibility/audit callers, but do
		// not pass an ungrounded entity into the timeline builder: it would fail
		// the text gate and poison the whole localized plan. Phrase grounding is
		// independent and remains available for this language.
		grounded := sources[:0]
		for _, source := range sources {
			if source.TextStart >= 0 && source.TextEnd > source.TextStart {
				grounded = append(grounded, source)
			}
		}
		sources = grounded
		if len(sources) == 0 {
			continue
		}
		// Entity annotations are candidates, not a reason to abort generation.
		// The Rust worker aligns every spoken surface in one batch; a name the
		// voiceover never said is omitted with a diagnostic and never gets an
		// estimated timestamp.
		if aligner == nil {
			return fmt.Errorf("entity timeline: phrase aligner is required")
		}
		names := make([]string, 0, len(sources))
		for _, source := range sources {
			name := strings.TrimSpace(source.SpokenName)
			if name == "" {
				name = source.Name
			}
			names = append(names, name)
		}
		alignments, err := aligner.AlignPhrases(ctx, capabilityaudio.PhraseAlignmentRequest{
			Timing: *ref.Timing, Phrases: names, AllowMissing: true,
		})
		if err != nil {
			return fmt.Errorf("entity timeline: scene %q align: %w", scene.ID, err)
		}
		byText := make(map[string]capabilityaudio.LocatedPhrase, len(alignments))
		for _, alignment := range alignments {
			byText[normalizeEntityPhrase(alignment.Text)] = alignment
		}
		spoken := sources[:0]
		for _, source := range sources {
			name := strings.TrimSpace(source.SpokenName)
			if name == "" {
				name = source.Name
			}
			alignment, ok := byText[normalizeEntityPhrase(name)]
			if !ok {
				reportTimingProjectionSkip(reporters, TimingProjectionSkip{SceneID: scene.ID, Surface: "entity", Cause: capabilityaudio.ErrPhraseNotFound})
				continue
			}
			source.Alignment = &alignment
			spoken = append(spoken, source)
		}
		sources = spoken
		if len(sources) == 0 {
			continue
		}
		segment, ok := resolvedByID[scene.ID]
		if !ok {
			continue
		}
		scenes = append(scenes, capabilityentities.SceneInput{
			SceneID:          scene.ID,
			SceneIndex:       i,
			Text:             text,
			VoiceoverAssetID: ref.ID,
			TimelineStartUS:  segment.TimelineStartUS,
			Timing:           *ref.Timing,
			Entities:         sources,
		})
	}
	if len(scenes) == 0 {
		return nil
	}
	timeline, err := capabilityentities.BuildEntityTimeline(capabilityentities.BuildInput{
		Language:   string(language),
		DurationUS: durationUS,
		Scenes:     scenes,
	})
	if err != nil {
		return err
	}
	result.EntityTimeline = &timeline
	return nil
}

func dropNumericFragmentsOverlappingEntities(sources []capabilityentities.EntitySource) []capabilityentities.EntitySource {
	protected := make([]annotationRuneSpan, 0, len(sources))
	for _, source := range sources {
		if !isNumericAnnotationType(source.Type) && source.TextStart >= 0 && source.TextEnd > source.TextStart {
			protected = append(protected, annotationRuneSpan{start: source.TextStart, end: source.TextEnd})
		}
	}
	filtered := sources[:0]
	for _, source := range sources {
		if isNumericAnnotationType(source.Type) && source.TextStart >= 0 && source.TextEnd > source.TextStart && spanOverlapsAny(source.TextStart, source.TextEnd, protected) {
			continue
		}
		filtered = append(filtered, source)
	}
	return filtered
}

func appendSemanticPersonCandidates(sources []capabilityentities.EntitySource, consolidation *contract.SemanticVisualConsolidation, sceneID, sceneText string) []capabilityentities.EntitySource {
	if consolidation == nil {
		return sources
	}
	seen := make(map[string]struct{}, len(sources))
	for _, source := range sources {
		seen[normalizeEntityPhrase(source.Name)] = struct{}{}
	}
	for _, candidate := range consolidation.ProductionCandidates {
		if candidate.Recipe != "entity_card" || !semanticCandidateInScene(candidate, sceneID) || !semanticCandidateHasPersonID(candidate.EntityIDs) {
			continue
		}
		name := strings.TrimSpace(candidate.Title)
		key := normalizeEntityPhrase(name)
		if name == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		span, ok := findEntitySpan(sceneText, name)
		if !ok {
			continue
		}
		sources = append(sources, capabilityentities.EntitySource{
			Name: name, SpokenName: span.Text, Type: "PERSON", Confidence: candidate.Priority,
			TextStart: span.StartRune, TextEnd: span.EndRune,
		})
		seen[key] = struct{}{}
	}
	return sources
}

func semanticCandidateInScene(candidate contract.SemanticProductionCandidate, sceneID string) bool {
	if candidate.SceneID == sceneID {
		return true
	}
	for _, id := range candidate.SceneIDs {
		if id == sceneID {
			return true
		}
	}
	return false
}

func semanticCandidateHasPersonID(ids []string) bool {
	for _, id := range ids {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(id)), "person_") {
			return true
		}
	}
	return false
}

func normalizeEntityPhrase(value string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(value)), " "))
}

// EntitySourcesFromAnnotations projects a scene's annotations onto the
// neutral EntitySource inputs consumed by the capability builder. It emits
// exactly ONE source per entity (entityRepeatPolicy = once_per_scene): the
// rune span of the entity's first mention is forwarded so the builder
// verifies the exact text anchor instead of re-deriving it. Later mentions
// of the same entity in the scene are intentionally NOT projected as
// separate sources.
func EntitySourcesFromAnnotations(ann *scriptpkg.SceneAnnotations, sceneText string) []capabilityentities.EntitySource {
	if ann == nil {
		return nil
	}
	var out []capabilityentities.EntitySource
	appendEntity := func(entity scriptpkg.AnnotatedEntity) {
		name := strings.TrimSpace(entity.CanonicalName)
		if name == "" {
			return
		}
		// CanonicalName is the identity key and may remain in the source
		// language. For translated annotations, the first mention is the
		// grounded surface that actually exists in the localized narration
		// (for example source "South Africa" -> Italian "Sud Africa"). Use
		// that surface for the text/timing gates without changing the identity
		// carried by the annotation itself.
		spokenName := annotationSpokenSurface(sceneText, name, entity.Mentions)
		groundedName := name
		// Value surfaces are not identities: their punctuation is semantically
		// significant ($2 vs 2, 25% vs 25). Keep the exact extracted surface as
		// the identity/timing key whenever it appears verbatim, rather than
		// allowing the localization matcher to normalize it away.
		isValueEntity := false
		switch scriptpkg.NormalizeAnnotationType(entity.Type) {
		case "DATE", "TIME", "NUMBER", "CARDINAL", "ORDINAL", "MONEY", "PERCENT":
			isValueEntity = true
			if exact, ok := findEntitySpan(sceneText, name); ok {
				spokenName = exact.Text
				groundedName = exact.Text
			} else if len(entity.Mentions) > 0 {
				// For localized values, only the annotation's verbatim mention
				// may substitute for its canonical surface. Do not reuse the
				// punctuation-insensitive name matcher result here.
				if exact, ok := findEntitySpan(sceneText, entity.Mentions[0].Text); ok {
					spokenName = exact.Text
					groundedName = exact.Text
				}
			}
		}
		// Prefer an exact source surface before the localization-tolerant
		// matcher. That matcher intentionally ignores punctuation for names,
		// but value entities such as "25%" and "$2" must keep punctuation
		// in the certified text span used by the entity timeline.
		_, exactNameFound := findEntitySpan(sceneText, groundedName)
		if !exactNameFound && !isValueEntity && strings.TrimSpace(spokenName) != "" {
			if _, exactSpokenFound := findEntitySpan(sceneText, spokenName); exactSpokenFound {
				groundedName = spokenName
			} else if _, mentionOK := FindLocalizedEntitySpan(sceneText, spokenName); mentionOK {
				groundedName = spokenName
			}
		}
		source := capabilityentities.EntitySource{
			Name:       groundedName,
			SpokenName: spokenName,
			Type:       strings.TrimSpace(entity.Type),
			Confidence: entity.Confidence,
			TextStart:  -1,
			TextEnd:    -1,
		}
		// Always forward a span freshly resolved against this language's
		// text. Serialized mention offsets can be stale after translation
		// (and a joined form such as "Sudafrica" changes the rune width),
		// so forwarding the old offsets would make a correctly grounded
		// entity fail the builder's explicit text gate.
		span, ok := findEntitySpan(sceneText, groundedName)
		if !ok && !isValueEntity {
			span, ok = FindLocalizedEntitySpan(sceneText, groundedName)
		}
		if ok {
			source.TextStart = span.StartRune
			source.TextEnd = span.EndRune
		}
		out = append(out, source)
	}
	for _, entity := range ann.PrimaryEntities {
		appendEntity(entity)
	}
	for _, entity := range ann.SecondaryEntities {
		// Brand fallback cards are editorial text, not spoken entity
		// occurrences. Keep them out of EntityTimeline; the planner owns
		// their certified mention spans from SceneAnnotations directly.
		if scriptpkg.NormalizeAnnotationType(entity.Type) == "LOGO" && entity.Image == nil {
			continue
		}
		appendEntity(entity)
	}
	// Numeric annotations are often parser fragments of a richer mention:
	// years/month/day pieces inside a DATE, or a leading number in a named
	// entity such as "50 Cent". They are not independent visual entities.
	// Keep a number only when its certified mention does not overlap a date or
	// named-entity mention in this scene.
	if len(out) > 1 {
		protected := annotationProtectedSpans(ann)
		filtered := out[:0]
		for _, source := range out {
			if isNumericAnnotationType(source.Type) && source.TextStart >= 0 && source.TextEnd > source.TextStart && spanOverlapsAny(source.TextStart, source.TextEnd, protected) {
				continue
			}
			filtered = append(filtered, source)
		}
		out = filtered
	}
	return out
}

type annotationRuneSpan struct{ start, end int }

func annotationProtectedSpans(ann *scriptpkg.SceneAnnotations) []annotationRuneSpan {
	var spans []annotationRuneSpan
	for _, entity := range append(append([]scriptpkg.AnnotatedEntity(nil), ann.PrimaryEntities...), ann.SecondaryEntities...) {
		typ := scriptpkg.NormalizeAnnotationType(entity.Type)
		if typ != "DATE" && typ != "PERSON" && typ != "ORG" && typ != "GPE" && typ != "LOCATION" && typ != "PRODUCT" && typ != "WORK_OF_ART" {
			continue
		}
		for _, mention := range entity.Mentions {
			if mention.StartRune >= 0 && mention.EndRune > mention.StartRune {
				spans = append(spans, annotationRuneSpan{start: mention.StartRune, end: mention.EndRune})
			}
		}
	}
	return spans
}

func isNumericAnnotationType(value string) bool {
	switch scriptpkg.NormalizeAnnotationType(value) {
	case "NUMBER", "CARDINAL", "ORDINAL", "MONEY", "PERCENT":
		return true
	default:
		return false
	}
}

func spanOverlapsAny(start, end int, spans []annotationRuneSpan) bool {
	for _, span := range spans {
		if start < span.end && span.start < end {
			return true
		}
	}
	return false
}

// annotationSpokenSurface returns the exact text at the grounded mention span
// for the TTS lookup. The annotation's canonical identity is deliberately not
// used to reconstruct a localized surface (for example "Mike Tyson" must not
// replace the German spoken "Mike Tysons"). For legacy source annotations
// whose span ends before an English possessive suffix, retain that suffix.
func annotationSpokenSurface(text, canonical string, mentions []scriptpkg.AnnotationSpan) string {
	if len(mentions) == 0 {
		if span, ok := FindLocalizedEntitySpan(text, canonical); ok {
			return span.Text
		}
		return canonical
	}
	mention := mentions[0]
	runes := []rune(text)
	if mention.StartRune >= 0 && mention.EndRune > mention.StartRune && mention.EndRune <= len(runes) {
		surface := string(runes[mention.StartRune:mention.EndRune])
		// An annotation span is usable only when it still points at the
		// annotation's own surface. Translation rewrites can leave stale
		// offsets; never accept the unrelated text at that offset.
		if strings.TrimSpace(mention.Text) == "" || strings.EqualFold(surface, mention.Text) || strings.EqualFold(surface, canonical) {
			end := mention.EndRune
			if strings.EqualFold(surface, canonical) && end < len(runes) && (runes[end] == '\'' || runes[end] == '’') {
				end++
				if end < len(runes) && (runes[end] == 's' || runes[end] == 'S') {
					end++
				}
				surface = string(runes[mention.StartRune:end])
			}
			return surface
		}
	}
	for _, candidate := range []string{mention.Text, canonical} {
		if span, ok := FindLocalizedEntitySpan(text, candidate); ok {
			return span.Text
		}
	}
	return canonical
}

// FindLocalizedEntitySpan finds a candidate in the requested text while
// tolerating localization orthography that joins or separates words (for
// example English/annotation "South Africa" versus Italian "Sudafrica").
// Matching ignores Unicode punctuation and spacing, but the returned span is
// the exact original text, so downstream TTS lookup and text grounding remain
// verbatim. No transliteration or semantic translation is invented here.
func FindLocalizedEntitySpan(text, candidate string) (scriptpkg.AnnotationSpan, bool) {
	want := make([]rune, 0, len([]rune(candidate)))
	parts := make([][]rune, 0, len(strings.Fields(candidate)))
	hasSingleRunePart := false
	for _, rawPart := range strings.Fields(strings.ToLower(strings.TrimSpace(candidate))) {
		part := make([]rune, 0, len([]rune(rawPart)))
		for _, r := range rawPart {
			if unicode.IsLetter(r) || unicode.IsNumber(r) {
				part = append(part, r)
			}
		}
		if len(part) == 0 {
			continue
		}
		if len(part) == 1 {
			hasSingleRunePart = true
		}
		parts = append(parts, part)
	}
	for _, r := range strings.ToLower(strings.TrimSpace(candidate)) {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			want = append(want, r)
		}
	}
	if len(want) == 0 {
		return scriptpkg.AnnotationSpan{}, false
	}
	runes := []rune(text)
	if len(parts) > 1 {
		if span, ok := findSegmentedEntitySpan(runes, parts); ok {
			return span, true
		}
		// A one-character token is meaningful in names such as "Model S" and
		// "Falcon 9". Flattened matching would also accept the ordinary word
		// "models" as "Model S", so require the actual token boundary.
		if hasSingleRunePart {
			return scriptpkg.AnnotationSpan{}, false
		}
	}
	for start, r := range runes {
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) {
			continue
		}
		matched := make([]rune, 0, len(want))
		end := start
		for ; end < len(runes) && len(matched) < len(want); end++ {
			if unicode.IsLetter(runes[end]) || unicode.IsNumber(runes[end]) {
				matched = append(matched, unicode.ToLower(runes[end]))
			}
		}
		if len(matched) != len(want) || string(matched) != string(want) {
			continue
		}
		return scriptpkg.AnnotationSpan{
			Text: string(runes[start:end]), StartRune: start, EndRune: end,
		}, true
	}
	return scriptpkg.AnnotationSpan{}, false
}

func findSegmentedEntitySpan(runes []rune, parts [][]rune) (scriptpkg.AnnotationSpan, bool) {
	for start, r := range runes {
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) {
			continue
		}
		cursor := start
		matched := true
		for partIndex, part := range parts {
			for _, want := range part {
				for cursor < len(runes) && !unicode.IsLetter(runes[cursor]) && !unicode.IsNumber(runes[cursor]) {
					cursor++
				}
				if cursor >= len(runes) || unicode.ToLower(runes[cursor]) != want {
					matched = false
					break
				}
				cursor++
			}
			if !matched {
				break
			}
			if partIndex < len(parts)-1 {
				separatorStart := cursor
				for cursor < len(runes) && !unicode.IsLetter(runes[cursor]) && !unicode.IsNumber(runes[cursor]) {
					cursor++
				}
				if cursor == separatorStart {
					matched = false
					break
				}
			}
		}
		if matched && (cursor == len(runes) || (!unicode.IsLetter(runes[cursor]) && !unicode.IsNumber(runes[cursor]))) {
			return scriptpkg.AnnotationSpan{Text: string(runes[start:cursor]), StartRune: start, EndRune: cursor}, true
		}
	}
	return scriptpkg.AnnotationSpan{}, false
}
