package audioasset

import (
	"context"
	"testing"
)

func TestNormalizeNarratorPitchLeavesBrianUntouched(t *testing.T) {
	input := &AudioInput{
		Voice:    "en-US-BrianMultilingualNeural",
		Language: "it",
		Pitch:    "-8Hz",
	}
	result := &AudioResult{
		Voice:     "en-US-BrianMultilingualNeural",
		LocalPath: "/path/that/must/not/be/read.mp3",
	}
	if err := normalizeNarratorPitch(context.Background(), input, result); err != nil {
		t.Fatalf("Brian must bypass Giuseppe F0 normalization: %v", err)
	}
	if result.LocalPath != "/path/that/must/not/be/read.mp3" {
		t.Fatalf("Brian output path changed to %q", result.LocalPath)
	}
}
