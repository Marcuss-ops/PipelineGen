package media

import (
	"context"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
)

type fakeSubtitleTracks struct {
	ready map[string]*detail.TextTrack
	cues  map[string][]detail.TimedCue
	all   map[string][]detail.TextTrack
}

func (f *fakeSubtitleTracks) FindReady(_ context.Context, assetID, language string, _ detail.TextTrackKind) (*detail.TextTrack, []detail.TimedCue, error) {
	key := assetID + "|" + language
	return f.ready[key], f.cues[key], nil
}

func (f *fakeSubtitleTracks) ListByAsset(_ context.Context, assetID string) ([]detail.TextTrack, error) {
	return f.all[assetID], nil
}

func confidenceOf(value float64) *float64 { return &value }

func TestAssetSubtitleProberRejectsLowConfidenceMisdetectedSource(t *testing.T) {
	prober := &assetSubtitleProber{tracks: &fakeSubtitleTracks{
		ready: map[string]*detail.TextTrack{},
		cues:  map[string][]detail.TimedCue{},
		all: map[string][]detail.TextTrack{"clip-1": {{
			AssetID: "clip-1", LanguageCode: "es", SourceLanguageCode: "es",
			TextKind: detail.TextTrackTranscript, Status: detail.TextTrackReady,
			IsCurrent: true, IsOriginal: true, Confidence: confidenceOf(0.43),
		}}},
	}}
	err := prober.ProbeClipSubtitle(context.Background(), "clip-1", "it")
	if err == nil || !strings.Contains(err.Error(), "unreliable source track") {
		t.Fatalf("error = %v, want an unreliable-source rejection", err)
	}
}

func TestAssetSubtitleProberAcceptsReliableSource(t *testing.T) {
	prober := &assetSubtitleProber{tracks: &fakeSubtitleTracks{
		ready: map[string]*detail.TextTrack{
			"clip-1|it": {AssetID: "clip-1", LanguageCode: "it", TextKind: detail.TextTrackTranscript, Status: detail.TextTrackReady, IsCurrent: true, IsOriginal: true},
		},
		cues: map[string][]detail.TimedCue{
			"clip-1|it": {{StartMs: 0, EndMs: 1000, Text: "ciao"}},
		},
		all: map[string][]detail.TextTrack{"clip-1": {{
			AssetID: "clip-1", LanguageCode: "it", SourceLanguageCode: "it",
			TextKind: detail.TextTrackTranscript, Status: detail.TextTrackReady,
			IsCurrent: true, IsOriginal: true,
		}}},
	}}
	if err := prober.ProbeClipSubtitle(context.Background(), "clip-1", "it"); err != nil {
		t.Fatalf("READY it track rejected: %v", err)
	}
}

func TestAssetSubtitleProberAcceptsHighConfidenceTranslatableSource(t *testing.T) {
	prober := &assetSubtitleProber{tracks: &fakeSubtitleTracks{
		ready: map[string]*detail.TextTrack{
			"clip-1|es": {AssetID: "clip-1", LanguageCode: "es", TextKind: detail.TextTrackTranscript, Status: detail.TextTrackReady, IsCurrent: true, IsOriginal: true, Confidence: confidenceOf(0.91)},
		},
		cues: map[string][]detail.TimedCue{
			"clip-1|es": {{StartMs: 0, EndMs: 1000, Text: "hola"}},
		},
		all: map[string][]detail.TextTrack{"clip-1": {{
			AssetID: "clip-1", LanguageCode: "es", SourceLanguageCode: "es",
			TextKind: detail.TextTrackTranscript, Status: detail.TextTrackReady,
			IsCurrent: true, IsOriginal: true, Confidence: confidenceOf(0.91),
		}}},
	}}
	if err := prober.ProbeClipSubtitle(context.Background(), "clip-1", "it"); err != nil {
		t.Fatalf("high-confidence source rejected: %v", err)
	}
}

func TestAssetSubtitleProberRejectsMissingTranslatorBeforeRender(t *testing.T) {
	track := detail.TextTrack{
		AssetID: "clip-1", LanguageCode: "es", SourceLanguageCode: "es",
		TextKind: detail.TextTrackTranscript, Status: detail.TextTrackReady,
		IsCurrent: true, IsOriginal: true, Confidence: confidenceOf(0.91),
	}
	prober := &assetSubtitleProber{translatorUnavailable: true, tracks: &fakeSubtitleTracks{
		ready: map[string]*detail.TextTrack{"clip-1|es": &track},
		cues:  map[string][]detail.TimedCue{"clip-1|es": {{StartMs: 0, EndMs: 1000, Text: "hola"}}},
		all:   map[string][]detail.TextTrack{"clip-1": {track}},
	}}
	if err := prober.ProbeClipSubtitle(context.Background(), "clip-1", "it"); err == nil || !strings.Contains(err.Error(), "SUBTITLE_TRANSLATOR_UNAVAILABLE") {
		t.Fatalf("missing translator error = %v", err)
	}
	if err := prober.ProbeClipSubtitle(context.Background(), "clip-1", "es"); err != nil {
		t.Fatalf("same-language source rejected: %v", err)
	}
}

func TestAssetSubtitleProberRejectsPromptTextTranscript(t *testing.T) {
	track := detail.TextTrack{
		AssetID: "clip-1", LanguageCode: "it", SourceLanguageCode: "it",
		TextKind: detail.TextTrackTranscript, Status: detail.TextTrackReady,
		IsCurrent: true, IsOriginal: true,
		TextContent: "Clip description: a man walks into the room",
	}
	prober := &assetSubtitleProber{tracks: &fakeSubtitleTracks{
		ready: map[string]*detail.TextTrack{"clip-1|it": &track},
		cues: map[string][]detail.TimedCue{
			"clip-1|it": {{StartMs: 0, EndMs: 1000, Text: "Clip description: a man walks into the room"}},
		},
		all: map[string][]detail.TextTrack{"clip-1": {track}},
	}}
	err := prober.ProbeClipSubtitle(context.Background(), "clip-1", "it")
	// The localized render rejects prompt/brief text; the preflight must use
	// the same predicate or the run dies at 83% (job bdbe47cf, 2026-12-09).
	if err == nil || !strings.Contains(err.Error(), "SOURCE_SUBTITLES_UNUSABLE") {
		t.Fatalf("error = %v, want SOURCE_SUBTITLES_UNUSABLE", err)
	}
}

func TestAssetSubtitleProberRejectsCuesOutsideTheRenderedWindow(t *testing.T) {
	track := detail.TextTrack{
		AssetID: "yt_clip_220_228", LanguageCode: "it", SourceLanguageCode: "it",
		TextKind: detail.TextTrackTranscript, Status: detail.TextTrackReady,
		IsCurrent: true, IsOriginal: true,
		TextContent: "si parla dopo il taglio",
	}
	prober := &assetSubtitleProber{tracks: &fakeSubtitleTracks{
		ready: map[string]*detail.TextTrack{"yt_clip_220_228|it": &track},
		cues: map[string][]detail.TimedCue{
			// Speech lives at 20–24 s of the clip; the hook renders 6.9 s from 0.
			"yt_clip_220_228|it": {{StartMs: 20000, EndMs: 24000, Text: "si parla dopo il taglio"}},
		},
		all: map[string][]detail.TextTrack{"yt_clip_220_228": {track}},
	}}
	if err := prober.ProbeClipSubtitle(context.Background(), "yt_clip_220_228", "it"); err != nil {
		t.Fatalf("without a window the track is a valid source: %v", err)
	}
	err := prober.ProbeClipSubtitleWindow(context.Background(), "yt_clip_220_228", "it", 0, 6917)
	if err == nil || !strings.Contains(err.Error(), "SOURCE_SUBTITLES_OUT_OF_WINDOW") {
		t.Fatalf("error = %v, want SOURCE_SUBTITLES_OUT_OF_WINDOW", err)
	}
	if !strings.Contains(err.Error(), "20000–24000 ms") {
		t.Fatalf("the rejection must name where the speech actually is: %v", err)
	}
	// A window that covers the cues is accepted: the same track serves a cut
	// that actually contains the speech.
	if err := prober.ProbeClipSubtitleWindow(context.Background(), "yt_clip_220_228", "it", 18000, 24000); err != nil {
		t.Fatalf("a window containing the cues must pass: %v", err)
	}
}

func TestAssetSubtitleProberAllowsUntranscribedClip(t *testing.T) {
	prober := &assetSubtitleProber{tracks: &fakeSubtitleTracks{
		ready: map[string]*detail.TextTrack{},
		cues:  map[string][]detail.TimedCue{},
		all:   map[string][]detail.TextTrack{},
	}}
	if err := prober.ProbeClipSubtitle(context.Background(), "clip-1", "it"); err != nil {
		t.Fatalf("a clip with no stored transcript must stay transcribable, got: %v", err)
	}
}

// Ticket 06: a READY track with zero cues can never feed burned captions, and
// the rejection must name that gap. Before this the operator got the generic
// "no READY timed subtitles" and no cause (rvXDnJoCgn4, 2026-12-13).
func TestAssetSubtitleProberRejectsReadyTrackWithZeroCues(t *testing.T) {
	track := detail.TextTrack{
		AssetID: "yt_rvXDnJoCgn4_247_257_v1", LanguageCode: "en", SourceLanguageCode: "en",
		TextKind: detail.TextTrackTranscript, Status: detail.TextTrackReady,
		IsCurrent: true, IsOriginal: true,
		TextContent: "a man walks into the room",
	}
	prober := &assetSubtitleProber{tracks: &fakeSubtitleTracks{
		ready: map[string]*detail.TextTrack{"yt_rvXDnJoCgn4_247_257_v1|en": &track},
		cues:  map[string][]detail.TimedCue{"yt_rvXDnJoCgn4_247_257_v1|en": nil},
		all:   map[string][]detail.TextTrack{"yt_rvXDnJoCgn4_247_257_v1": {track}},
	}}
	err := prober.ProbeClipSubtitle(context.Background(), "yt_rvXDnJoCgn4_247_257_v1", "en")
	if err == nil || !strings.Contains(err.Error(), "SOURCE_SUBTITLES_NO_CUES") {
		t.Fatalf("error = %v, want SOURCE_SUBTITLES_NO_CUES", err)
	}
}

// A track the acquisition stored FAILED must be named too, so "never
// transcribed" and "transcribed with nothing usable" stay distinguishable.
func TestAssetSubtitleProberNamesFailedTranscriptTrack(t *testing.T) {
	track := detail.TextTrack{
		AssetID: "clip-1", LanguageCode: "en", SourceLanguageCode: "en",
		TextKind: detail.TextTrackTranscript, Status: detail.TextTrackFailed,
		IsCurrent: true, IsOriginal: true,
	}
	prober := &assetSubtitleProber{tracks: &fakeSubtitleTracks{
		ready: map[string]*detail.TextTrack{},
		cues:  map[string][]detail.TimedCue{},
		all:   map[string][]detail.TextTrack{"clip-1": {track}},
	}}
	err := prober.ProbeClipSubtitle(context.Background(), "clip-1", "en")
	if err == nil || !strings.Contains(err.Error(), "SOURCE_SUBTITLES_NOT_READY") {
		t.Fatalf("error = %v, want SOURCE_SUBTITLES_NOT_READY", err)
	}
}
