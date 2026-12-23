package payloadcheck

import (
	"fmt"
	"strings"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

const (
	// RaccordoMaxWords is the narrated bridge ceiling between original clips.
	RaccordoMaxWords = 45
	// Final videos use a 30-to-45-minute duration contract; editorial
	// sub-budgets scale with the requested range.
	LongformMinDurationMS     = scriptpkg.EditorialMinDurationMS
	LongformMaxDurationMS     = scriptpkg.EditorialMaxDurationMS
	MinLongformClipPlacements = 8
	MinOriginalClipAudioMS    = LongformMinDurationMS / 2
)

// editorialBudgetErrors enforces the duration-scaled final-video editorial
// contract at submission time. Short/archive payloads with no final-video
// duration contract keep their existing behaviour.
func editorialBudgetErrors(item *scriptpkg.GenerationItemV2, ref string) []string {
	if item == nil {
		return nil
	}
	spec := item.ScriptParams
	segments := spec.Segments
	hasEpilogue := false
	hasNoVoiceoverClips := false
	hasNarration := false
	for _, seg := range segments {
		if isEpilogueSegment(seg) {
			hasEpilogue = true
		}
		if isClipPlacement(seg) {
			hasNoVoiceoverClips = true
		}
		if isNarratedSegment(seg) && !isIntroSegment(seg) && !isEpilogueSegment(seg) {
			hasNarration = true
		}
	}
	longform := (spec.MinDurationMS >= LongformMinDurationMS || spec.MaxDurationMS >= LongformMinDurationMS) &&
		(hasEpilogue || hasNoVoiceoverClips || hasNarration)
	if !longform {
		return nil
	}

	var out []string
	// Duration contract is mandatory for longform (advisory on short runs).
	if spec.MinDurationMS <= 0 || spec.MaxDurationMS <= 0 {
		out = append(out, fmt.Sprintf("%s: DURATION_CONTRACT_MISSING longform requires min_duration_ms and max_duration_ms", ref))
	}
	if spec.MinDurationMS > 0 && spec.MinDurationMS < LongformMinDurationMS {
		out = append(out, fmt.Sprintf("%s: DURATION_CONTRACT_BELOW_MINIMUM min_duration_ms=%d, minimum is %d (30 minutes)", ref, spec.MinDurationMS, LongformMinDurationMS))
	}
	if spec.MinDurationMS > LongformMaxDurationMS || spec.MaxDurationMS > LongformMaxDurationMS {
		out = append(out, fmt.Sprintf("%s: DURATION_CONTRACT_ABOVE_MAXIMUM min_duration_ms=%d max_duration_ms=%d, maximum is %d (45 minutes)", ref, spec.MinDurationMS, spec.MaxDurationMS, LongformMaxDurationMS))
	}

	// Epilogue word limits scale with the requested duration; runtime verifies
	// the actual synthesized voiceover length.
	bounds := scriptpkg.EditorialBudgetForRange(spec.MinDurationMS, spec.MaxDurationMS)
	epilogueWords := 0
	epilogueIDs := make([]string, 0, 2)
	for _, seg := range segments {
		if !isEpilogueSegment(seg) {
			continue
		}
		epilogueIDs = append(epilogueIDs, editorialBudgetSegmentLabel(seg))
		epilogueWords += declaredSegmentWords(seg)
	}
	switch {
	case epilogueWords < bounds.MinEpilogueWords:
		out = append(out, fmt.Sprintf("%s: EPILOGUE_WORD_BUDGET_MISSING epilogue %s declares %d words, want %d-%d",
			ref, strings.Join(epilogueIDs, ","), epilogueWords, bounds.MinEpilogueWords, bounds.MaxEpilogueWords))
	case epilogueWords > bounds.MaxEpilogueWords:
		out = append(out, fmt.Sprintf("%s: EPILOGUE_WORD_BUDGET_EXCEEDED epilogue %s declares %d words, max %d",
			ref, strings.Join(epilogueIDs, ","), epilogueWords, bounds.MaxEpilogueWords))
	}

	// Trailing narration after the last original clip placement is the
	// runtime's fallback epilogue measurement ("everything after the last
	// clip"). It must respect the same ceiling as the declared epilogue, or a
	// payload that passes here fails the measured editorial budget after TTS
	// (2026-12-23, 10 jobs with an 11min narrated coda).
	if lastClip := lastClipPlacementIndex(segments); lastClip >= 0 {
		trailingWords := 0
		trailingIDs := make([]string, 0, 2)
		for _, seg := range segments[lastClip+1:] {
			if !isNarratedSegment(seg) || isEpilogueSegment(seg) {
				continue
			}
			trailingWords += declaredSegmentWords(seg)
			trailingIDs = append(trailingIDs, editorialBudgetSegmentLabel(seg))
		}
		if trailingWords > bounds.MaxEpilogueWords {
			out = append(out, fmt.Sprintf("%s: EPILOGUE_WORD_BUDGET_EXCEEDED trailing narration after the last clip %s declares %d words, max %d",
				ref, strings.Join(trailingIDs, ","), trailingWords, bounds.MaxEpilogueWords))
		}
	}

	// Narrated bridges (raccordi) must stay short when the body alternates
	// with original clip cutaways.
	if hasNoVoiceoverClips {
		for _, seg := range segments {
			if !isNarratedSegment(seg) || isIntroSegment(seg) || isEpilogueSegment(seg) {
				continue
			}
			words := declaredSegmentWords(seg)
			if words > RaccordoMaxWords {
				out = append(out, fmt.Sprintf("%s: RACCORDO_WORD_BUDGET_EXCEEDED segment %s declares %d words, max %d",
					ref, editorialBudgetSegmentLabel(seg), words, RaccordoMaxWords))
			}
		}
	}

	// Minimum number of original clip placements.
	placements := 0
	for _, seg := range segments {
		if isClipPlacement(seg) {
			placements++
		}
	}
	if hasNoVoiceoverClips && placements < bounds.MinClipPlacements {
		out = append(out, fmt.Sprintf("%s: CLIP_PLACEMENT_BUDGET_MISSING longform declares %d original clip placements, want at least %d",
			ref, placements, bounds.MinClipPlacements))
	}

	// Original clip audio share estimated from declared clip windows. Only
	// evaluated when both the clip windows and the duration contract exist.
	if hasNoVoiceoverClips && spec.MaxDurationMS > 0 {
		var clipMS int64
		for _, seg := range segments {
			if isClipPlacement(seg) && seg.DurationMS > 0 {
				clipMS += seg.DurationMS
			}
		}
		if clipMS > 0 {
			if clipMS < bounds.MinClipAudioMS {
				out = append(out, fmt.Sprintf("%s: CLIP_AUDIO_BUDGET_SHORTFALL declared original clip audio is %.1f minutes, want at least %.1f minutes for this duration",
					ref, float64(clipMS)/60_000, float64(bounds.MinClipAudioMS)/60_000))
			}
			if clipMS > bounds.MaxClipAudioMS {
				out = append(out, fmt.Sprintf("%s: CLIP_AUDIO_BUDGET_EXCEEDED declared original clip audio is %.1f minutes, max %.1f minutes for this duration",
					ref, float64(clipMS)/60_000, float64(bounds.MaxClipAudioMS)/60_000))
			}
		}
	}

	// Mix policy: alternating original clips and TTS narration must not fall
	// back to the ducked-clip default that leaves clip voices under the
	// narrator.
	if hasNoVoiceoverClips && hasNarration && !declaresVoiceoverOnly(item) {
		out = append(out, fmt.Sprintf("%s: MIX_POLICY_REQUIRED longform alternates original clips and TTS narration; set audio.mix_policy to voiceover_only", ref))
	}
	return out
}

func declaresVoiceoverOnly(item *scriptpkg.GenerationItemV2) bool {
	for _, raw := range []string{string(item.Audio.MixPolicy)} {
		normalized := strings.ToLower(strings.TrimSpace(raw))
		if normalized == "voiceover_only" || normalized == "voiceoveronly" {
			return true
		}
	}
	return false
}

func isEpilogueSegment(seg scriptpkg.ScriptSegment) bool {
	identity := strings.ToLower(seg.ID + " " + seg.Kind)
	return strings.Contains(identity, "epilog") || strings.Contains(identity, "outro")
}

// IsEpilogueSegment reports whether a segment is the episode's concluding
// epilogue, for preflight checks that must run before the generation pipeline.
func IsEpilogueSegment(seg scriptpkg.ScriptSegment) bool { return isEpilogueSegment(seg) }

func isIntroSegment(seg scriptpkg.ScriptSegment) bool {
	return strings.Contains(strings.ToLower(seg.ID+" "+seg.Kind), "intro")
}

func isClipPlacement(seg scriptpkg.ScriptSegment) bool {
	if seg.NoVoiceover && len(seg.ClipIDs) > 0 {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(seg.Kind), "clip") && len(seg.ClipIDs) > 0
}

func isNarratedSegment(seg scriptpkg.ScriptSegment) bool {
	if seg.NoVoiceover {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(seg.Kind), "clip") {
		return false
	}
	return declaredSegmentWords(seg) > 0 || strings.EqualFold(strings.TrimSpace(seg.Kind), "narration")
}

func declaredSegmentWords(seg scriptpkg.ScriptSegment) int {
	if seg.TargetWords > 0 {
		return seg.TargetWords
	}
	if seg.MaxWords > 0 {
		return seg.MaxWords
	}
	return 0
}

func editorialBudgetSegmentLabel(seg scriptpkg.ScriptSegment) string {
	if strings.TrimSpace(seg.ID) != "" {
		return strings.TrimSpace(seg.ID)
	}
	if strings.TrimSpace(seg.Kind) != "" {
		return strings.TrimSpace(seg.Kind)
	}
	return "<unnamed>"
}

// lastClipPlacementIndex returns the index of the last original clip placement
// in the payload, or -1 when the payload declares none.
func lastClipPlacementIndex(segments []scriptpkg.ScriptSegment) int {
	last := -1
	for i, seg := range segments {
		if isClipPlacement(seg) {
			last = i
		}
	}
	return last
}
