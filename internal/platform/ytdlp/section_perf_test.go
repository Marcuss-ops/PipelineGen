// Package ytdlp — section performance pins (October 2026 GPU cutover).
//
// Sectioned (--download-sections) fetches are bounded ranges, not channel
// scrapes: they use a wider fragment budget (8), carry an input-side GPU
// decode flag, and prefer hardware-decodable codecs (H.264 first) so the
// unavoidable yt-dlp-internal re-encode never pays a libdav1d software
// AV1 decode.
package ytdlp

import (
	"reflect"
	"strings"
	"testing"
)

func TestSectionConcurrentFragmentsArgDefault(t *testing.T) {
	t.Setenv(EnvSectionConcurrentFragments, "")
	t.Setenv(EnvConcurrentFragments, "")
	b := &CommandBuilder{}
	if got, want := b.SectionConcurrentFragmentsArg(), []string{"--concurrent-fragments", "8"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("SectionConcurrentFragmentsArg() = %v, want %v", got, want)
	}
}

func TestSectionConcurrentFragmentsArgEnvOverrideAndClamp(t *testing.T) {
	b := &CommandBuilder{}

	t.Setenv(EnvSectionConcurrentFragments, "12")
	if got := b.SectionConcurrentFragmentsArg(); !reflect.DeepEqual(got, []string{"--concurrent-fragments", "12"}) {
		t.Fatalf("override 12: got %v", got)
	}

	t.Setenv(EnvSectionConcurrentFragments, "99")
	if got := b.SectionConcurrentFragmentsArg(); !reflect.DeepEqual(got, []string{"--concurrent-fragments", "16"}) {
		t.Fatalf("override 99: got %v, want clamp to 16", got)
	}

	t.Setenv(EnvSectionConcurrentFragments, "0")
	if got := b.SectionConcurrentFragmentsArg(); !reflect.DeepEqual(got, []string{"--concurrent-fragments", "1"}) {
		t.Fatalf("override 0: got %v, want clamp to 1", got)
	}

	t.Setenv(EnvSectionConcurrentFragments, "garbage")
	t.Setenv(EnvConcurrentFragments, "")
	if got := b.SectionConcurrentFragmentsArg(); !reflect.DeepEqual(got, []string{"--concurrent-fragments", "8"}) {
		t.Fatalf("override garbage: got %v, want default 8", got)
	}
}

func TestSectionConcurrentFragmentsArgFallsBackToGenericKnob(t *testing.T) {
	t.Setenv(EnvSectionConcurrentFragments, "")
	t.Setenv(EnvConcurrentFragments, "6")
	b := &CommandBuilder{}
	if got := b.SectionConcurrentFragmentsArg(); !reflect.DeepEqual(got, []string{"--concurrent-fragments", "6"}) {
		t.Fatalf("generic fallback: got %v, want width 6", got)
	}
	// The full-source default is untouched by the section budget.
	if got := b.ConcurrentFragmentsArg(); !reflect.DeepEqual(got, []string{"--concurrent-fragments", "6"}) {
		t.Fatalf("full-source knob: got %v, want width 6", got)
	}
}

func TestSectionInputDownloaderArgs(t *testing.T) {
	b := &CommandBuilder{}

	t.Run("default auto hwaccel plus bounded HTTP range", func(t *testing.T) {
		t.Setenv(EnvHWAccel, "")
		t.Setenv(EnvSectionHTTPChunkBytes, "")
		got := b.SectionInputDownloaderArgs()
		want := []string{"--downloader-args", "ffmpeg_i:-hwaccel auto -request_size 4194304 -multiple_requests 1"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	t.Run("explicit cuda passthrough", func(t *testing.T) {
		t.Setenv(EnvHWAccel, "cuda")
		t.Setenv(EnvSectionHTTPChunkBytes, "")
		got := b.SectionInputDownloaderArgs()
		want := []string{"--downloader-args", "ffmpeg_i:-hwaccel cuda -request_size 4194304 -multiple_requests 1"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v", got)
		}
	})

	t.Run("off disables hwaccel but keeps the range flags", func(t *testing.T) {
		t.Setenv(EnvHWAccel, "off")
		t.Setenv(EnvSectionHTTPChunkBytes, "")
		got := b.SectionInputDownloaderArgs()
		want := []string{"--downloader-args", "ffmpeg_i:-request_size 4194304 -multiple_requests 1"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	t.Run("chunk size env override and invalid fallback", func(t *testing.T) {
		t.Setenv(EnvHWAccel, "off")
		t.Setenv(EnvSectionHTTPChunkBytes, "2097152")
		if got := b.SectionInputDownloaderArgs(); !strings.Contains(got[1], "-request_size 2097152") {
			t.Fatalf("override: got %v", got)
		}
		t.Setenv(EnvSectionHTTPChunkBytes, "garbage")
		if got := b.SectionInputDownloaderArgs(); !strings.Contains(got[1], "-request_size 4194304") {
			t.Fatalf("garbage fallback: got %v", got)
		}
	})

	t.Run("off keeps hwaccel only (rollback for ffmpeg without request_size)", func(t *testing.T) {
		t.Setenv(EnvHWAccel, "cuda")
		t.Setenv(EnvSectionHTTPChunkBytes, "off")
		got := b.SectionInputDownloaderArgs()
		want := []string{"--downloader-args", "ffmpeg_i:-hwaccel cuda"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})
}

// TestSectionFormatPrefersHardwareDecodableCodecs pins the October 2026
// codec order: H.264 (avc1) first, VP9 second, unconstrained fallback last.
// Without the preference the selector matched AV1 (itag 399) and forced a
// libdav1d software decode + re-encode per section.
func TestSectionFormatPrefersHardwareDecodableCodecs(t *testing.T) {
	sel := DefaultYouTubeSectionFormatSelectors
	avc := strings.Index(sel, "vcodec^=avc1")
	vp9 := strings.Index(sel, "vcodec^=vp09")
	if avc < 0 {
		t.Fatalf("section selector must prefer avc1 first: %q", sel)
	}
	if vp9 < 0 {
		t.Fatalf("section selector must include a vp09 alternative: %q", sel)
	}
	if avc > vp9 {
		t.Fatalf("avc1 preference must precede vp09: %q", sel)
	}
	// The unconstrained fallback stays so exotic sources still download.
	if !strings.Contains(sel, "bv*[height<=1080][ext=mp4]+ba[ext=m4a]") {
		t.Fatalf("section selector must keep the unconstrained fallback: %q", sel)
	}
}
