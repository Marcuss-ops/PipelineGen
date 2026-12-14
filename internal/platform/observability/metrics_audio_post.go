// Package observability — metrics_audio_post.go (ticket perf-waste-20261214/06).
//
// Audio post-processing rewrites each TTS segment once (decode + silence
// filter + AAC encode). Older runs also probed the cleaned file in a second
// media-executor call. The run already records the whole `audio_post` stage,
// but this split showed that the probe consumed a material share of its time.
//
// These collectors provide them:
//
//	voiceover_audio_post_seconds{stage="silence_edit"|"probe"}
//	voiceover_audio_post_total{result="ok"|"error"}
//
// When both the TTS source duration and the executor's edit map are present,
// the adapter now derives the cleaned duration and skips the probe. Probe
// timings remain useful for legacy callers that require the compatibility
// fallback.
package observability

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// VoiceoverAudioPostSeconds times the per-segment rewrite and any fallback probe.
var VoiceoverAudioPostSeconds = promauto.NewHistogramVec(prometheus.HistogramOpts{
	Name: "voiceover_audio_post_seconds",
	Help: "Per-segment audio post step duration by stage (silence_edit = media rewrite, probe = compatibility duration lookup).",
	// A segment is 1–20 s of audio: the silence edit lands in tens of ms when
	// it is all spawn overhead and in seconds when the encode dominates.
	Buckets: []float64{0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 20},
}, []string{"stage"})

// VoiceoverAudioPostTotal counts processed segments by result.
var VoiceoverAudioPostTotal = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "voiceover_audio_post_total",
	Help: "Per-segment audio post results.",
}, []string{"result"})
