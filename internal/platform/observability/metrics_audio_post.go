// Package observability — metrics_audio_post.go (ticket perf-waste-20261214/06).
//
// The per-segment audio post-processing path runs one media-executor process per
// TTS segment: a silence removal that rewrites the file (spawn + decode +
// filter + AAC encode) and then a probe of the cleaned file (a second process,
// decode only). The run already records the whole `audio_post` stage per
// segment, which is why the cost was visible (45 × ~4 s per job) but its SPLIT
// was not: the ticket must decide between "batch the spawns" and "stop
// rewriting the file", and those two answers need different numbers.
//
// These collectors provide them:
//
//	voiceover_audio_post_seconds{stage="silence_edit"|"probe"}
//	voiceover_audio_post_total{result="ok"|"error"}
//
// If probe is a large share, the fix is to stop re-probing (the executor's edit
// map already describes the cleaned timeline). If silence_edit dominates, the
// spawn or the encode dominates and only a batch or a non-destructive edit map
// helps.
package observability

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// VoiceoverAudioPostSeconds times the two per-segment steps separately.
var VoiceoverAudioPostSeconds = promauto.NewHistogramVec(prometheus.HistogramOpts{
	Name: "voiceover_audio_post_seconds",
	Help: "Per-segment audio post step duration by stage (silence_edit = spawn+decode+encode, probe = decode only).",
	// A segment is 1–20 s of audio: the silence edit lands in tens of ms when
	// it is all spawn overhead and in seconds when the encode dominates.
	Buckets: []float64{0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 20},
}, []string{"stage"})

// VoiceoverAudioPostTotal counts processed segments by result, so the ratio
// "processes per segment" is visible next to the durations.
var VoiceoverAudioPostTotal = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "voiceover_audio_post_total",
	Help: "Per-segment audio post steps by result.",
}, []string{"result"})
