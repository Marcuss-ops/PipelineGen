package assemblyready

import (
	"strings"
	"testing"

	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

func canonicalFacts() VideoFacts {
	return VideoFacts{
		Codec:              "h264",
		Profile:            "high",
		Level:              40,
		HasBFrames:         0,
		Width:              1920,
		Height:             1080,
		PixelFormat:        "yuv420p",
		FPSNum:             24,
		FPSDen:             1,
		ExtradataSHA256:    kernelmedia.CanonicalVideoExtradataSHA256,
		GOPFrames:          48,
		GOPAligned:         true,
		FirstFrameKeyframe: true,
		ClosedGOP:          true,
	}
}

func TestCanonicalFactsAreAssemblyReady(t *testing.T) {
	if problems := canonicalFacts().Deficiencies(); len(problems) != 0 {
		t.Fatalf("canonical facts reported %v", problems)
	}
	if !canonicalFacts().AssemblyReady() {
		t.Fatal("canonical facts are not assembly-ready")
	}
}

// The exact failure the remote worker reported for the Al Bano/Romina library:
// level 4.1, 2 B-frames and a non-canonical avcC. The local gate must name all
// three, not just the first one it notices.
func TestDeficienciesNameLevelBFramesAndExtradata(t *testing.T) {
	facts := canonicalFacts()
	facts.Level = 41
	facts.HasBFrames = 2
	facts.ExtradataSHA256 = "0556bdf2f8b2" + strings.Repeat("0", 52)

	problems := facts.Deficiencies()
	joined := strings.Join(problems, "; ")
	for _, want := range []string{"level=4.1 (atteso 4.0)", "b_frames=2 (atteso 0)", "extradata=0556bdf2f8b2…"} {
		if !strings.Contains(joined, want) {
			t.Errorf("deficiencies %q missing %q", joined, want)
		}
	}
	if facts.AssemblyReady() {
		t.Fatal("non-canonical facts reported assembly-ready")
	}
}

func TestDeficienciesNameMissingExtradataAndGeometry(t *testing.T) {
	facts := canonicalFacts()
	facts.ExtradataSHA256 = ""
	facts.Width, facts.Height = 1280, 720
	facts.FPSNum, facts.FPSDen = 30, 1
	joined := strings.Join(facts.Deficiencies(), "; ")
	for _, want := range []string{"extradata assente", "1280x720 (atteso 1920x1080)", "fps=30/1 (atteso 24/1)"} {
		if !strings.Contains(joined, want) {
			t.Errorf("deficiencies %q missing %q", joined, want)
		}
	}
}

func TestMetadataRoundTrip(t *testing.T) {
	facts := canonicalFacts()
	stored := facts.Metadata()
	rebuilt, ok := FromMetadata(func(key string) string { return stored[key] })
	if !ok {
		t.Fatal("FromMetadata reported the facts as absent after Metadata()")
	}
	if rebuilt != facts {
		t.Fatalf("round trip = %+v, want %+v", rebuilt, facts)
	}
}

// A row indexed before the bitstream audit has no presence marker: the gate
// must treat it as UNKNOWN rather than reconstructing zero values as facts.
func TestFromMetadataWithoutMarkerIsUnknown(t *testing.T) {
	if _, ok := FromMetadata(func(string) string { return "" }); ok {
		t.Fatal("row without the probe marker reported measured facts")
	}
}

// A row measured by the previous probe has the profile facts but no GOP
// evidence. It is not assembly-ready until it is re-indexed with the full
// bitstream audit (ticket 20), and the gate must say why.
func TestFromMetadataLegacyRowNeedsGOPReindex(t *testing.T) {
	stored := map[string]string{
		MetaVideoProbe:           ProbeToolFFprobe,
		MetaVideoCodec:           "h264",
		MetaVideoProfile:         "high",
		MetaVideoLevel:           "4.0",
		MetaVideoBFrames:         "0",
		MetaVideoWidth:           "1920",
		MetaVideoHeight:          "1080",
		MetaVideoPixelFormat:     "yuv420p",
		MetaVideoFPS:             "24/1",
		MetaVideoExtradataSHA256: kernelmedia.CanonicalVideoExtradataSHA256,
	}
	facts, ok := FromMetadata(func(key string) string { return stored[key] })
	if !ok {
		t.Fatalf("legacy row = %+v, want measured facts", facts)
	}
	if facts.AssemblyReady() {
		t.Fatal("legacy row without GOP evidence reported assembly-ready")
	}
	joined := strings.Join(facts.Deficiencies(), "; ")
	for _, want := range []string{"primo frame non keyframe", "GOP non allineato", "GOP aperto"} {
		if !strings.Contains(joined, want) {
			t.Errorf("legacy deficiencies %q missing %q", joined, want)
		}
	}
	if got := (VideoFacts{Codec: "h264", Profile: "high", Level: 40, Width: 1920, Height: 1080, PixelFormat: "yuv420p", FPSNum: 24, FPSDen: 1, ExtradataSHA256: kernelmedia.CanonicalVideoExtradataSHA256, GOPAligned: true, FirstFrameKeyframe: true, ClosedGOP: true}).AssemblyReady(); !got {
		t.Fatal("the parsed profile facts must not be the reason the legacy row is refused")
	}
	if got := (VideoFacts{Level: 41}).LevelLabel(); got != "4.1" {
		t.Fatalf("LevelLabel(41) = %q, want 4.1", got)
	}
	if got := parseLevel("40"); got != 40 {
		t.Fatalf("parseLevel(40) = %d, want 40", got)
	}
}

func TestFFprobePathTracksConfiguredFFmpeg(t *testing.T) {
	if got := FFprobePath("/usr/local/bin/ffmpeg"); got != "/usr/local/bin/ffprobe" {
		t.Fatalf("FFprobePath = %q", got)
	}
	if got := FFprobePath("ffmpeg"); got != "ffprobe" {
		t.Fatalf("FFprobePath(bare) = %q", got)
	}
}
