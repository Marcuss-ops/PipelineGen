package overlayplan

import (
	"testing"

	capabilityoverlay "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays"
)

func TestSpreadSceneImagesDistributesStillsAcrossLongScene(t *testing.T) {
	const (
		sceneStartUS = int64(100_000_000)
		sceneEndUS   = int64(250_000_000)
	)
	images := make([]capabilityoverlay.ImageCandidate, 6)
	for i := range images {
		images[i] = capabilityoverlay.ImageCandidate{StartUS: sceneStartUS + int64(i)*5_400_000, DurationUS: 5_000_000}
	}

	spreadSceneImages(images, sceneStartUS, sceneEndUS)

	if images[0].StartUS != sceneStartUS+5_000_000 {
		t.Fatalf("first image starts at %d, want opening card window end %d", images[0].StartUS, sceneStartUS+5_000_000)
	}
	if images[len(images)-1].StartUS+images[len(images)-1].DurationUS > sceneEndUS-5_000_000 {
		t.Fatalf("last image ends at %d, must leave transition buffer before %d", images[len(images)-1].StartUS+images[len(images)-1].DurationUS, sceneEndUS)
	}
	if images[len(images)-1].StartUS-images[0].StartUS < 100_000_000 {
		t.Fatalf("images still cluster near the start: first=%d last=%d", images[0].StartUS, images[len(images)-1].StartUS)
	}
	for i := 1; i < len(images); i++ {
		if images[i].StartUS < images[i-1].StartUS+images[i-1].DurationUS {
			t.Fatalf("images %d and %d overlap", i-1, i)
		}
		if images[i].StartMs != images[i].StartUS/1000 || images[i].EndMs != (images[i].StartUS+images[i].DurationUS+999)/1000 {
			t.Fatalf("millisecond projection is inconsistent for image %d: %+v", i, images[i])
		}
	}
}

func TestSpreadSceneImagesKeepsShortSceneScheduleWhenItCannotFit(t *testing.T) {
	images := []capabilityoverlay.ImageCandidate{
		{StartUS: 5_000_000, DurationUS: 5_000_000},
		{StartUS: 10_400_000, DurationUS: 5_000_000},
	}
	before := append([]capabilityoverlay.ImageCandidate(nil), images...)
	spreadSceneImages(images, 0, 18_000_000)
	for i := range images {
		if images[i] != before[i] {
			t.Fatalf("short scene schedule changed: got %+v want %+v", images, before)
		}
	}
}
