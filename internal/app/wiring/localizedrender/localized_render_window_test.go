package localizedrender

import (
	"strings"
	"testing"

	scriptgeneration "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
)

func TestLocalizedRenderRejectsSourceOutPastClip(t *testing.T) {
	in := scriptgeneration.LocalizedRenderInput{SceneID: "epilogo", ClipDurationMS: 62_000, SourceOutMS: 724_000}
	if err := validateLocalizedRenderSourceWindow(in); err == nil || !strings.Contains(err.Error(), "source_out_ms=724000") {
		t.Fatalf("expected source_out rejection, got %v", err)
	}
}

func TestLocalizedRenderClampsMaxDurationToClip(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   scriptgeneration.LocalizedRenderInput
		want int64
	}{
		{
			name: "max duration past clip",
			in:   scriptgeneration.LocalizedRenderInput{SceneID: "capitolo-08", ClipDurationMS: 59_000, MaxDurationMS: 60_000},
			want: 59_000,
		},
		{
			name: "max past clip with source in",
			in:   scriptgeneration.LocalizedRenderInput{SceneID: "epilogo", ClipDurationMS: 62_000, SourceInMS: 10_000, MaxDurationMS: 70_000},
			want: 62_000,
		},
		{
			name: "max past explicit source window",
			in:   scriptgeneration.LocalizedRenderInput{SceneID: "scene-intro", ClipDurationMS: 15_000, SourceInMS: 0, SourceOutMS: 12_000, MaxDurationMS: 15_000},
			want: 12_000,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			normalizeLocalizedRenderSourceWindow(&tc.in)
			if tc.in.MaxDurationMS != tc.want {
				t.Fatalf("max_duration_ms = %d, want %d", tc.in.MaxDurationMS, tc.want)
			}
			if err := validateLocalizedRenderSourceWindow(tc.in); err != nil {
				t.Fatalf("clamped window rejected: %v", err)
			}
		})
	}
}

func TestTicket15PhysicalClipDurationAllowsCap06AndCap08AfterTTS(t *testing.T) {
	for _, tc := range []struct {
		name         string
		clipDuration int64
		sourceOut    int64
		ttsWindow    int64
	}{
		// The old 14.8s number is TTS estimate; clip physical duration is 35s.
		{name: "cap-06", clipDuration: 35_000, sourceOut: 16_000, ttsWindow: 16_000},
		// The old 11.6s number is TTS estimate; clip physical duration is 15s.
		{name: "cap-08", clipDuration: 15_000, sourceOut: 12_000, ttsWindow: 12_000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := scriptgeneration.LocalizedRenderInput{
				SceneID: tc.name, ClipDurationMS: tc.clipDuration,
				SourceOutMS: tc.sourceOut, MaxDurationMS: tc.ttsWindow,
			}
			if err := validateLocalizedRenderSourceWindow(in); err != nil {
				t.Fatalf("physical clip duration %dms must cover source window %dms and TTS window %dms: %v", tc.clipDuration, tc.sourceOut, tc.ttsWindow, err)
			}
		})
	}
}

func TestValidateLocalizedRenderSourceWindowAcceptsWithinClip(t *testing.T) {
	for _, in := range []scriptgeneration.LocalizedRenderInput{
		{ClipDurationMS: 62_000, SourceOutMS: 62_000, MaxDurationMS: 62_000},
		{ClipDurationMS: 62_000, SourceInMS: 10_000, SourceOutMS: 30_000, MaxDurationMS: 20_000},
		{ClipDurationMS: 0, SourceOutMS: 999_000, MaxDurationMS: 999_000},
	} {
		if err := validateLocalizedRenderSourceWindow(in); err != nil {
			t.Fatalf("valid window rejected: %v", err)
		}
	}
}
