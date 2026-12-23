package observability

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Video certification probes (TP-15). Every call to assemblyready.ProbeVideo
// is either a miss (a real ffprobe -count_frames decode under the global
// semaphore) or a hit served by the SHA-256 certificate cache.
var (
	// FFprobeProbeTotal counts probe resolutions by cache outcome
	// ("hit" = served from L1/L2 certificate cache, "miss" = real ffprobe run).
	FFprobeProbeTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ffprobe_probe_total",
		Help: "Total video certificate probes resolved, by cache outcome",
	}, []string{"cache"})

	// FFprobeProbeSeconds measures the wall-clock duration of a real ffprobe
	// probe execution (from slot acquisition to process exit). Cache hits are
	// not observed so they cannot dilute the latency histogram.
	FFprobeProbeSeconds = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "ffprobe_probe_seconds",
		Help:    "Wall-clock seconds of real ffprobe certificate probes",
		Buckets: []float64{0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60, 120},
	})

	// FFprobeInflight is the number of ffprobe processes currently executing
	// under the global concurrency semaphore.
	FFprobeInflight = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "ffprobe_inflight",
		Help: "Number of ffprobe certificate probes currently executing",
	})

	// VideoCertificateCacheEntries is the number of certificates currently held
	// in the in-process L1 cache of assemblyready.ProbeVideo.
	VideoCertificateCacheEntries = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "video_certificate_cache_entries",
		Help: "Number of video certificates held in the in-process L1 cache",
	})
)
