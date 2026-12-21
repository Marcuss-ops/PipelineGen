package payloadcheck

import (
	"fmt"
	"strings"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

const (
	// RaccordoMaxWords is the narrated bridge ceiling between original clips.
	RaccordoMaxWords = 45
	// Minimum original-clip placements in a longform episode.
	MinLongformClipPlacements = 25
	// Minimum original clip audio requested by the user for each episode.
	MinOriginalClipAudioMS = 25 * 60_000
	// Minimum share is a secondary guard, calculated against the minimum
	// runtime target rather than the maximum ceiling (which is not the goal).
	minOriginalClipShare = 0.50
	// A payload declaring at least this minimum final duration is longform.
	LongformMinDurationMS = 35 * 60_000
)

// editorialBudgetErrors enforces the 2026-12-15 longform editorial contract at
// submission time. It only activates on payloads that declare a longform
// duration contract (>=35 min) so short/archive payloads keep their existing
// behaviour.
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

	// Epilogue aggregate word budget (900-1350 words); runtime verifies duration.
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
	case epilogueWords < scriptpkg.LongformEpilogueMinWords:
		out = append(out, fmt.Sprintf("%s: EPILOGUE_WORD_BUDGET_MISSING epilogue %s declares %d words, want %d-%d",
			ref, strings.Join(epilogueIDs, ","), epilogueWords, scriptpkg.LongformEpilogueMinWords, scriptpkg.LongformEpilogueMaxWords))
	case epilogueWords > scriptpkg.LongformEpilogueMaxWords:
		out = append(out, fmt.Sprintf("%s: EPILOGUE_WORD_BUDGET_EXCEEDED epilogue %s declares %d words, max %d",
			ref, strings.Join(epilogueIDs, ","), epilogueWords, scriptpkg.LongformEpilogueMaxWords))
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
	if hasNoVoiceoverClips && placements < MinLongformClipPlacements {
		out = append(out, fmt.Sprintf("%s: CLIP_PLACEMENT_BUDGET_MISSING longform declares %d original clip placements, want at least %d",
			ref, placements, MinLongformClipPlacements))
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
			if clipMS < MinOriginalClipAudioMS {
				out = append(out, fmt.Sprintf("%s: CLIP_AUDIO_BUDGET_SHORTFALL declared original clip audio is %.1f minutes, want at least 25 minutes",
					ref, float64(clipMS)/60_000))
			}
			share := float64(clipMS) / float64(spec.MinDurationMS)
			if share < minOriginalClipShare {
				out = append(out, fmt.Sprintf("%s: CLIP_SHARE_BELOW_MIN declared original clip audio is %.1f%% of minimum target duration, want at least %.0f%%",
					ref, share*100, minOriginalClipShare*100))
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
