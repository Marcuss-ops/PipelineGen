package renderunits

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

// Ticket 15 regression: the coverage comparison must use the physical clip
// duration certified by the catalog (media_assets.video_stream_duration_ms,
// 24/1 fps), never the scene's TTS estimate. The four scenes that failed on
// 16/12 had "copertura" numbers that were exactly the word-count speech
// estimate (37w=14.8s, 29w=11.6s, 28w=11.2s, 16w=6.4s); the physical clips are
// longer and fit every request.
func TestTicket15CatalogPhysicalDurationCoversEveryFailedScene(t *testing.T) {
	cases := []struct {
		name         string
		clipID       string
		physicalMS   int64 // video_stream_duration_ms certified in the media catalog
		requestMS    int64
		estimated    bool
		wantWindowMS int64
	}{
		{"garlasco06-cap06", "yt_o7RqneY0p7Y_1202_1237_v1", 35_000, 16_000, false, 16_000},
		{"garlasco06-cap08", "yt_0qYStIsqLOo_70_85_v1", 15_000, 12_000, false, 12_000},
		{"malanga01-cap02", "yt_fJkLLRZiMhQ_440_464_v1", 24_000, 12_000, false, 12_000},
		{"crepet03-cap03", "yt_fJkLLRZiMhQ_91_118_v1", 27_000, 8_000, false, 8_000},
		// Estimated narration window shorter than the physical clip: the
		// window stays the narration length, coverage is still the physical one.
		{"garlasco06-cap06-estimated", "yt_o7RqneY0p7Y_1202_1237_v1", 35_000, 16_000, true, 16_000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clip := &contract.ClipReference{
				ID: tc.clipID, DurationUS: tc.physicalMS * 1000,
				SourceInMS: 0, SourceOutMS: tc.requestMS,
				SourceWindowEstimated: tc.estimated,
			}
			scene := contract.Scene{
				ID: tc.name, DurationMS: tc.requestMS,
				Clip: clip, Clips: []*contract.ClipReference{clip},
			}
			unit := RenderUnitsForScene(scene)[0]
			in, out, window := LocalizedRenderUnitWindow(unit)
			if in != 0 || out != tc.requestMS || window != tc.wantWindowMS {
				t.Fatalf("window = [%d,%d) %dms, want [0,%d) %dms",
					in, out, window, tc.requestMS, tc.wantWindowMS)
			}
			_, _, _, physical := LocalizedRenderUnitClipFields(unit)
			if physical != tc.physicalMS {
				t.Fatalf("physical clip duration = %dms, want %dms from the catalog", physical, tc.physicalMS)
			}
			if window > physical {
				t.Fatalf("%s: request %dms exceeds certified physical coverage %dms", tc.name, window, physical)
			}
		})
	}
}

func TestTicket15EstimatedWindowNeverExceedsPhysicalClip(t *testing.T) {
	// A narration estimate longer than the clip must be capped to the real
	// physical end instead of asking the source for missing frames.
	clip := &contract.ClipReference{
		ID: "yt_0qYStIsqLOo_70_85_v1", DurationUS: 15_000_000,
		SourceInMS: 0, SourceOutMS: 20_000, SourceWindowEstimated: true,
	}
	scene := contract.Scene{ID: "cap-08", DurationMS: 20_000, Clip: clip, Clips: []*contract.ClipReference{clip}}
	unit := RenderUnitsForScene(scene)[0]
	in, out, window := LocalizedRenderUnitWindow(unit)
	if in != 0 || out != 15_000 || window != 15_000 {
		t.Fatalf("estimated overflow window = [%d,%d) %dms, want capped [0,15000)", in, out, window)
	}
	if _, _, _, physical := LocalizedRenderUnitClipFields(unit); physical != 15_000 {
		t.Fatalf("physical = %dms, want 15000ms", physical)
	}
}

func TestTicket15UnknownPhysicalDurationIsNeverTheTTSEstimate(t *testing.T) {
	// When the clip has no probe-measured duration yet, the render unit must
	// report 0 (unknown) so the adapter resolves it: reporting the scene's
	// speech estimate (11.2s for 28 words) was the original ticket 15 bug.
	clip := &contract.ClipReference{
		ID:         "yt_fJkLLRZiMhQ_440_464_v1",
		SourceInMS: 0, SourceOutMS: 11_200, SourceWindowEstimated: true,
	}
	scene := contract.Scene{ID: "cap-02", DurationMS: 11_200, Clip: clip, Clips: []*contract.ClipReference{clip}}
	unit := RenderUnitsForScene(scene)[0]
	if _, _, _, physical := LocalizedRenderUnitClipFields(unit); physical != 0 {
		t.Fatalf("physical clip duration = %dms, want 0 (unknown) instead of the 11.2s TTS estimate", physical)
	}
	in, out, window := LocalizedRenderUnitWindow(unit)
	if in != 0 || out != 0 || window != 0 {
		t.Fatalf("window = [%d,%d) %dms, want unresolved [0,0) so the adapter measures the physical source", in, out, window)
	}
}
