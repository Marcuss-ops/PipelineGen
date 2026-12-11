// Package scripts — duration_estimate.go: the ingress duration estimate.
//
// The 2026-12-06 v30 series declared 38-47 minutes and delivered 25-30. The
// declared number came from summing planned duration_ms values as if they were
// synthesized audio. This estimator deliberately does NOT trust planned windows
// for narrated scenes: it uses the text the voice will actually speak
// (verbatim source, or the declared word target for generated prose) divided by
// the configured speech rate, and adds the real playback windows of fixed
// media (no_voiceover segments, intro, outro).
package scriptgeneration

import (
	"sort"
	"strconv"
	"strings"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// DurationContribution is one scene's share of the estimated timeline.
type DurationContribution struct {
	ID         string
	DurationMS int64
}

// DurationEstimate is the deterministic preflight estimate of the final
// runtime, with the contributors that produced it.
type DurationEstimate struct {
	EstimatedMS     int64
	MinMS           int64
	MaxMS           int64
	Contributors    []DurationContribution
	UnknownSegments int
}

// EstimateRequestDurationForLanguage is the calibrated form: the base rate
// comes from the measured language profile (speech_profiles.json) and is then
// scaled by the payload's tts_rate, which accepts both "+10%" and "1.1x".
// An unknown language keeps the canonical 150 wpm rather than borrowing a
// neighbouring language's pace.
func EstimateRequestDurationForLanguage(spec scriptpkg.ScriptSpec, intro, outro *scriptpkg.FixedSection, ttsRate, language string) DurationEstimate {
	estimate := DurationEstimate{MinMS: spec.MinDurationMS, MaxMS: spec.MaxDurationMS}
	base, _ := SpeechWordsPerMinute(language)
	wpm := base * parseSpeechRateMultiplier(ttsRate)
	if wpm < 30 {
		wpm = 30
	}

	add := func(id string, ms int64) {
		if ms <= 0 {
			return
		}
		estimate.EstimatedMS += ms
		estimate.Contributors = append(estimate.Contributors, DurationContribution{ID: id, DurationMS: ms})
	}

	for _, section := range []struct {
		id      string
		section *scriptpkg.FixedSection
	}{{"intro", intro}, {"outro", outro}} {
		if section.section == nil {
			continue
		}
		add(section.id, fixedSectionWindowMS(section.section))
	}

	for i, segment := range spec.Segments {
		id := segment.ID
		if id == "" {
			id = "segment-" + strconv.Itoa(i)
		}
		if segment.NoVoiceover {
			add(id, segment.DurationMS)
			continue
		}
		// Final narration is measured from the words the voice has to say. An
		// explicit duration_ms is the editorial window for the scene, not
		// synthesized audio: the 2026-12-06 v30 contexts declared 25 words in
		// 46-80 s windows, and summing those windows claimed 38-47 minutes while
		// the delivered files were 25-30. Only a no_voiceover cutaway (above)
		// owns a real playback window here.
		text := segment.SourceText
		if !spec.SourceTextVerbatim {
			// For generated narration SourceText is editorial grounding for the
			// model, not a transcript the voice reads verbatim. Estimate the
			// generated passage from its declared budget so a short brief does
			// not make a 30–45 minute job look like a four-minute video.
			words := segment.TargetWords
			if words == 0 {
				words = segment.MaxWords
			}
			if words == 0 && scriptpkg.WordCount(text) == 0 {
				// Generated segment with no declared budget: the canonical
				// default is 80 words per scene.
				words = 80
			}
			if words > 0 {
				text = wordsAsText(words)
			}
		} else if scriptpkg.WordCount(text) == 0 {
			if segment.TargetWords > 0 {
				text = wordsAsText(segment.TargetWords)
			} else if segment.MaxWords > 0 {
				text = wordsAsText(segment.MaxWords)
			} else {
				estimate.UnknownSegments++
				continue
			}
		}
		add(id, scriptpkg.EstimateSpeechDurationMS(text, int(wpm+0.5)))
	}

	sort.SliceStable(estimate.Contributors, func(i, j int) bool {
		return estimate.Contributors[i].DurationMS > estimate.Contributors[j].DurationMS
	})
	return estimate
}

// TopContributors returns at most n contributors, largest first.
func (e DurationEstimate) TopContributors(n int) []DurationContribution {
	if n <= 0 || len(e.Contributors) == 0 {
		return nil
	}
	if n > len(e.Contributors) {
		n = len(e.Contributors)
	}
	return e.Contributors[:n]
}

// WithinRange reports whether the estimate honours the declared duration
// contract. A zero bound is unbounded on that side.
func (e DurationEstimate) WithinRange() bool {
	if e.MinMS <= 0 && e.MaxMS <= 0 {
		return true
	}
	if e.MinMS > 0 && e.EstimatedMS < e.MinMS {
		return false
	}
	return e.MaxMS <= 0 || e.EstimatedMS <= e.MaxMS
}

func fixedSectionWindowMS(section *scriptpkg.FixedSection) int64 {
	if section == nil {
		return 0
	}
	playback := section.NormalizedPlayback()
	if playback.SourceOutMS > playback.SourceInMS {
		return int64(playback.SourceOutMS - playback.SourceInMS)
	}
	return 0
}

// wordsAsText produces a string with n words so the canonical estimator owns
// the words-per-minute arithmetic (one implementation, not two).
func wordsAsText(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSpace(strings.Repeat("parola ", n))
}

// parseSpeechRateMultiplier converts every rate spelling the payloads use into
// a speech multiplier: "+10%" -> 1.10, "-10%" -> 0.90, "1.1x" -> 1.10,
// "110" -> 1.10, "1.1" -> 1.10. Unparseable input keeps 1.0.
func parseSpeechRateMultiplier(raw string) float64 {
	text := strings.ToLower(strings.TrimSpace(raw))
	if text == "" {
		return 1.0
	}
	switch {
	case strings.HasSuffix(text, "x"):
		value, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(text, "x")), 64)
		if err != nil || value <= 0 {
			return 1.0
		}
		return value
	case strings.HasSuffix(text, "%"):
		value, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(text, "%")), 64)
		if err != nil {
			return 1.0
		}
		return 1.0 + value/100.0
	default:
		value, err := strconv.ParseFloat(text, 64)
		if err != nil || value <= 0 {
			return 1.0
		}
		if value > 10 { // "110" is a percentage, not 110x
			value /= 100.0
		}
		return value
	}
}
