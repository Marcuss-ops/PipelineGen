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
		SARNum:             1,
		SARDen:             1,
		TimeBaseNum:        1,
		TimeBaseDen:        kernelmedia.CanonicalVideoTimescale,
		ColorRange:         "tv",
		ColorSpace:         "bt709",
		ColorTransfer:      "bt709",
		ColorPrimaries:     "bt709",
		FieldOrder:         "progressive",
		ExtradataSHA256:    kernelmedia.CanonicalVideoExtradataSHA256,
		GOPFrames:          48,
		GOPAligned:         true,
		FirstFrameKeyframe: true,
		ClosedGOP:          true,
		// The canonical lane starts at PTS 0 and the probe must have measured
		// it: an unknown start timestamp is a deficiency, not a zero value.
		FirstPacketPTSTime:  0,
		FirstPacketPTSKnown: true,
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

// P2-01 #139: the copy-only choice is a pure function of the certified facts
// plus their provenance, and an unmeasured row fails closed instead of being
// silently accepted or repaired.
func TestDecideCopyOnlyIsPureAndFailClosed(t *testing.T) {
	copyOnly, problems := DecideCopyOnly(canonicalFacts(), true)
	if !copyOnly || len(problems) != 0 {
		t.Fatalf("canonical measured facts must be copy-only, got copy=%v problems=%v", copyOnly, problems)
	}
	if copyOnly, problems := DecideCopyOnly(canonicalFacts(), false); copyOnly || len(problems) == 0 {
		t.Fatalf("unmeasured facts must fail closed, got copy=%v problems=%v", copyOnly, problems)
	}
	facts := canonicalFacts()
	facts.HasBFrames = 2
	if copyOnly, problems := DecideCopyOnly(facts, true); copyOnly || len(problems) == 0 {
		t.Fatalf("B-frames must force re-encode, got copy=%v problems=%v", copyOnly, problems)
	}
	if !canonicalFacts().AssemblyReady() {
		t.Fatal("DecideCopyOnly must not mutate the facts it inspects")
	}
}

// The start timestamp is part of the contract: a row whose probe never read
// the first packet PTS must be refused with the re-index remedy, and a
// measured non-zero origin must name the value. Regression for d177b02c1.
func TestDeficienciesNameUnmeasuredStartTimestamp(t *testing.T) {
	facts := canonicalFacts()
	facts.FirstPacketPTSKnown = false
	if joined := strings.Join(facts.Deficiencies(), "; "); !strings.Contains(joined, "timestamp iniziale video non misurato") {
		t.Fatalf("deficiencies %q do not name the unmeasured origin", joined)
	}
	facts.FirstPacketPTSKnown = true
	facts.FirstPacketPTSTime = 0.08
	if joined := strings.Join(facts.Deficiencies(), "; "); !strings.Contains(joined, "timestamp iniziale video 0.080000 s") {
		t.Fatalf("deficiencies %q do not name the shifted origin", joined)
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

// The verdict compares the ffprobe codec_name ("h264"), not the encoder that
// produced the bytes ("libx264"): the message must name the value the file
// actually carries and the value ffprobe would have to report.
func TestDeficienciesNameTheStreamCodecNotTheEncoder(t *testing.T) {
	facts := canonicalFacts()
	facts.Codec = "hevc"
	joined := strings.Join(facts.Deficiencies(), "; ")
	if !strings.Contains(joined, "codec=hevc (atteso h264)") {
		t.Fatalf("deficiencies %q do not name the measured stream codec", joined)
	}
}

// The second certified lane is a full assembly source, not an exception: a row
// measured with the fixed-GOP NVENC avcC is assembly-ready, and the gate still
// names any third identity. The handoff negotiation, not this row-level gate,
// is what refuses a plan that would mix the two lanes.
func TestCertifiedNVENCFactsAreAssemblyReady(t *testing.T) {
	facts := canonicalFacts()
	facts.ExtradataSHA256 = kernelmedia.NVENCVideoExtradataSHA256
	if problems := facts.Deficiencies(); len(problems) != 0 {
		t.Fatalf("certified NVENC facts reported %v", problems)
	}
	if !facts.AssemblyReady() {
		t.Fatal("certified NVENC facts are not assembly-ready")
	}
	facts.ExtradataSHA256 = "0556bdf2f8b2" + strings.Repeat("0", 52)
	if facts.AssemblyReady() {
		t.Fatal("a third avcC must not become assembly-ready")
	}
	if joined := strings.Join(facts.Deficiencies(), "; "); !strings.Contains(joined, "7201ce80a2b2…") || !strings.Contains(joined, "fee62853c6f6…") {
		t.Fatalf("the refusal must name both certified lanes: %q", joined)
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
	if got := (VideoFacts{Codec: "h264", Profile: "high", Level: 40, Width: 1920, Height: 1080, PixelFormat: "yuv420p", FPSNum: 24, FPSDen: 1,
		SARNum: 1, SARDen: 1, TimeBaseNum: 1, TimeBaseDen: kernelmedia.CanonicalVideoTimescale,
		ColorRange: "tv", ColorSpace: "bt709", ColorTransfer: "bt709", ColorPrimaries: "bt709", FieldOrder: "progressive",
		ExtradataSHA256: kernelmedia.CanonicalVideoExtradataSHA256, GOPAligned: true, FirstFrameKeyframe: true, ClosedGOP: true,
		FirstPacketPTSKnown: true}).AssemblyReady(); !got {
		t.Fatal("the parsed profile facts must not be the reason the legacy row is refused")
	}
	if got := (VideoFacts{Level: 41}).LevelLabel(); got != "4.1" {
		t.Fatalf("LevelLabel(41) = %q, want 4.1", got)
	}
	if got := parseLevel("40"); got != 40 {
		t.Fatalf("parseLevel(40) = %d, want 40", got)
	}
}

// The three pixel facts that the decoder-configuration hash covers only
// indirectly — and that the negotiated non-canonical lane does not hash at all —
// must be named on their own, because each one is a real defect with a real
// remedy.
func TestDeficienciesNameThePixelAspectTimeBaseAndColour(t *testing.T) {
	facts := canonicalFacts()
	facts.SARNum, facts.SARDen = 16, 15
	facts.TimeBaseNum, facts.TimeBaseDen = 1, 24000
	facts.ColorTransfer = "iec61966-2-1"
	facts.FieldOrder = "tt"
	joined := strings.Join(facts.Deficiencies(), "; ")
	for _, want := range []string{
		"SAR 16:15 (atteso 1:1)",
		"timebase video 1/24000 (atteso 1/90000 o 1/12288)",
		"colore tv/bt709/iec61966-2-1/bt709 (atteso tv/bt709/bt709/bt709)",
		"field_order=tt (atteso progressive)",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("deficiencies %q missing %q", joined, want)
		}
	}
}

// A row measured before these facts existed is UNKNOWN, not canonical: the gate
// says so once, with the remedy, instead of silently accepting the file.
func TestDeficienciesNameUnmeasuredPixelFacts(t *testing.T) {
	facts := canonicalFacts()
	facts.SARNum, facts.SARDen = 0, 0
	facts.TimeBaseNum, facts.TimeBaseDen = 0, 0
	facts.ColorRange, facts.ColorSpace, facts.ColorTransfer, facts.ColorPrimaries = "", "", "", ""
	facts.FieldOrder = ""
	joined := strings.Join(facts.Deficiencies(), "; ")
	for _, want := range []string{
		"SAR non misurata",
		"timebase video non misurata",
		"colore non misurato",
		"field_order non misurato",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("deficiencies %q missing %q", joined, want)
		}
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

// Ticket belen-stefano-postmortem/01: a failed probe used to write
// video_first_packet_pts_time=0.000000, and FromMetadata called that
// "measured". The explicit marker makes the two answers distinguishable.
func TestMetadataKeepsUnknownOriginUnknown(t *testing.T) {
	facts := canonicalFacts()
	facts.FirstPacketPTSKnown = false

	metadata := facts.Metadata()
	if _, ok := metadata[MetaVideoFirstPacketPTS]; ok {
		t.Fatalf("unknown origin wrote %s=%q; presence is not evidence", MetaVideoFirstPacketPTS, metadata[MetaVideoFirstPacketPTS])
	}
	if got := metadata[MetaVideoFirstPacketPTSKnown]; got != "false" {
		t.Fatalf("%s = %q, want false", MetaVideoFirstPacketPTSKnown, got)
	}

	rebuilt, ok := FromMetadata(func(key string) string { return metadata[key] })
	if !ok {
		t.Fatal("row with a probe marker was reported as pre-audit")
	}
	if rebuilt.FirstPacketPTSKnown {
		t.Fatal("an unmeasured origin came back as known")
	}
	if problems := strings.Join(rebuilt.Deficiencies(), "; "); !strings.Contains(problems, "timestamp iniziale video non misurato") {
		t.Fatalf("deficiencies %q lost the unmeasured-origin remedy", problems)
	}
}

func TestMetadataRoundTripsMeasuredZeroOrigin(t *testing.T) {
	facts := canonicalFacts() // known=true, PTS=0
	metadata := facts.Metadata()
	if got := metadata[MetaVideoFirstPacketPTS]; got != "0.000000" {
		t.Fatalf("%s = %q, want 0.000000", MetaVideoFirstPacketPTS, got)
	}
	if got := metadata[MetaVideoFirstPacketPTSKnown]; got != "true" {
		t.Fatalf("%s = %q, want true", MetaVideoFirstPacketPTSKnown, got)
	}
	rebuilt, ok := FromMetadata(func(key string) string { return metadata[key] })
	if !ok || !rebuilt.FirstPacketPTSKnown || rebuilt.FirstPacketPTSTime != 0 {
		t.Fatalf("rebuilt facts = %+v ok=%v, want a measured zero origin", rebuilt, ok)
	}
	if problems := rebuilt.Deficiencies(); len(problems) != 0 {
		t.Fatalf("measured zero origin reported %v", problems)
	}
}

// A legacy row carries the old PTS key without the marker. It must be treated
// as unknown and re-probed, even though the old value happens to be zero.
func TestLegacyPTSValueWithoutMarkerStaysUnknown(t *testing.T) {
	metadata := canonicalFacts().Metadata()
	delete(metadata, MetaVideoFirstPacketPTSKnown)
	metadata[MetaVideoFirstPacketPTS] = "0.000000"

	rebuilt, ok := FromMetadata(func(key string) string { return metadata[key] })
	if !ok {
		t.Fatal("row with a probe marker was reported as pre-audit")
	}
	if rebuilt.FirstPacketPTSKnown {
		t.Fatal("legacy value without the marker was accepted as certified")
	}
}
