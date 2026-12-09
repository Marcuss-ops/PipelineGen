package detail

import "strings"

// The localized render lane and the media preflight must answer the same
// question with the same rule: "can this track + its cues be used as the timed
// subtitle source of a render?". They used to answer it with two different
// predicates, and the gap was expensive: on 2026-12-09 job
// job_1796817193511570337_bdbe47cf passed preflight, spent 25.3 minutes on
// script, TTS and overlays, and then failed at 83% with
// "original subtitle track ... has no usable timed cues"
// (localized_render_enqueuer.go). The preflight accepted a READY track with
// cues but did not reject prompt-like text; the render lane did. One predicate,
// used by both, is the fix.

// minSubtitleSourceConfidence is the floor below which an ASR track is not
// trusted as the clip's source language. Short dialect clips are regularly
// misdetected as es/hr/bn with confidence 0.19-0.59; treating those rows as
// authoritative forces a translation from a language the audio is not in and
// fails the render after script and TTS. When the requested language track is
// missing, a low-confidence foreign track is ignored and the caller generates
// a transcript in the language the job actually declares.
const minSubtitleSourceConfidence = 0.65

// AuthoritativeSubtitleSource reports whether a track is a SOURCE track rather
// than a previous translation output. A translated row must never become the
// source for the next locale (ListReadyLanguages is alphabetically sorted).
func AuthoritativeSubtitleSource(track *TextTrack) bool {
	if track == nil {
		return false
	}
	if track.IsOriginal {
		return true
	}
	language := strings.TrimSpace(track.LanguageCode)
	sourceLanguage := strings.TrimSpace(track.SourceLanguageCode)
	return track.SourceType != TextSourceTranslation && (sourceLanguage == "" || sourceLanguage == language)
}

// ReliableSubtitleSource reports whether an ASR row's detected language is
// trustworthy. Rows without a confidence value are trusted (legacy data).
func ReliableSubtitleSource(track *TextTrack) bool {
	if track == nil || track.Confidence == nil {
		return true
	}
	return *track.Confidence >= minSubtitleSourceConfidence
}

// InvalidSubtitleText reports whether the persisted text is a scene brief or
// prompt that an older run wrongly stored as a transcript. Burning it would
// caption the video with instructions instead of speech.
func InvalidSubtitleText(trackText string, cues []TimedCue) bool {
	invalid := func(value string) bool {
		text := strings.ToLower(strings.TrimSpace(value))
		return strings.Contains(text, "clip description:") || strings.Contains(text, "source text:") ||
			strings.Contains(text, "write a script") || strings.Contains(text, "write a narration") ||
			strings.Contains(text, "write a brief") || strings.Contains(text, "write a summary")
	}
	if invalid(trackText) {
		return true
	}
	for _, cue := range cues {
		if invalid(cue.Text) {
			return true
		}
	}
	return false
}

// UsableSubtitleSource is the single answer both the preflight and the
// localized render use: an authoritative source track with timed cues that are
// not prompt text. Reliability is deliberately NOT folded in here because the
// render lane applies it separately when it selects among source languages;
// callers that need the stricter rule compose ReliableSubtitleSource with it.
func UsableSubtitleSource(track *TextTrack, cues []TimedCue) bool {
	if track == nil || len(cues) == 0 {
		return false
	}
	if !AuthoritativeSubtitleSource(track) {
		return false
	}
	return !InvalidSubtitleText(track.TextContent, cues)
}
