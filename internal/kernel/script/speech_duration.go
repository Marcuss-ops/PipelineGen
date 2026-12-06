package script

import "strings"

// DefaultSpeechWordsPerMinute is the canonical narration rate used when a
// caller does not supply one. It mirrors the bootstrap default
// (scripts.defaults.words_per_minute) so an estimated duration and the text
// budget the generator uses cannot disagree.
const DefaultSpeechWordsPerMinute = 150

// EstimateSpeechDurationMS derives a narration window from its text. It is the
// deterministic fallback for segments whose text is already final (verbatim
// source text) but which carry no explicit duration_ms: without it the audio
// compiler has no usable duration for the scene and fails after generation,
// TTS and render work has already been spent.
//
// The estimate is only valid for FINAL text. Generated segments must keep using
// the duration of the audio that was actually synthesized; estimating from
// their prompt would re-introduce the class of bug where a planned duration was
// mistaken for a measured one.
func EstimateSpeechDurationMS(text string, wordsPerMinute int) int64 {
	words := len(strings.Fields(text))
	if words == 0 {
		return 0
	}
	if wordsPerMinute <= 0 {
		wordsPerMinute = DefaultSpeechWordsPerMinute
	}
	ms := int64(words) * 60_000 / int64(wordsPerMinute)
	if ms <= 0 {
		return 1
	}
	return ms
}
