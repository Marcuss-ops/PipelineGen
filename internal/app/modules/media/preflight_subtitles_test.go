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
