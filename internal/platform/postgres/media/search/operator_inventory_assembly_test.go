package search

import (
	"encoding/json"
	"strings"
	"testing"

	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
)

func canonicalMetadataJSON(t *testing.T) string {
	t.Helper()
	facts := assemblyready.VideoFacts{
		Codec:               "h264", // ffprobe codec_name the contract compares
		Profile:             kernelmedia.CanonicalVideoCodecProfile,
		Level:               40,
		Width:               kernelmedia.CanonicalWidth,
		Height:              kernelmedia.CanonicalHeight,
		PixelFormat:         kernelmedia.CanonicalVideoPixelFormat,
		FPSNum:              kernelmedia.CanonicalFPSNum,
		FPSDen:              kernelmedia.CanonicalFPSDen,
		SARNum:              1,
		SARDen:              1,
		TimeBaseNum:         1,
		TimeBaseDen:         kernelmedia.CanonicalVideoTimescale,
		ColorRange:          kernelmedia.CanonicalVideoColorRange,
		ColorSpace:          kernelmedia.CanonicalVideoColorSpace,
		ColorTransfer:       kernelmedia.CanonicalVideoColorTransfer,
		ColorPrimaries:      kernelmedia.CanonicalVideoColorPrimaries,
		FieldOrder:          "progressive",
		ExtradataSHA256:     kernelmedia.CanonicalVideoExtradataSHA256,
		GOPFrames:           kernelmedia.CanonicalVideoGOP,
		GOPAligned:          true,
		FirstFrameKeyframe:  true,
		ClosedGOP:           true,
		FirstPacketPTSKnown: true,
	}
	if !facts.AssemblyReady() {
		t.Fatalf("fixture facts are not assembly-ready: %v", facts.Deficiencies())
	}
	blob, err := json.Marshal(facts.Metadata())
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(blob)
}

func TestAssemblyReadinessFromMetadataJSON(t *testing.T) {
	if known, ready, reason := assemblyReadinessFromMetadataJSON(canonicalMetadataJSON(t)); !known || !ready || reason != "" {
		t.Fatalf("canonical metadata = known:%v ready:%v reason:%q, want measured ready with no reason", known, ready, reason)
	}
	if known, ready, reason := assemblyReadinessFromMetadataJSON(""); known || ready || reason != "" {
		t.Fatalf("empty metadata = known:%v ready:%v reason:%q, want unknown with no invented reason", known, ready, reason)
	}
	if known, ready, reason := assemblyReadinessFromMetadataJSON(`{"video_probe":"ffprobe"}`); !known || ready || reason == "" {
		t.Fatalf("probe marker without facts = known:%v ready:%v reason:%q, want measured not-ready WITH a reason", known, ready, reason)
	}
	if known, ready, reason := assemblyReadinessFromMetadataJSON(`not-json`); known || ready || reason != "" {
		t.Fatalf("unparsable metadata = known:%v ready:%v reason:%q, want unknown", known, ready, reason)
	}
	// The second certified lane is assembly-ready too; a third hash is not.
	var metadata map[string]string
	if err := json.Unmarshal([]byte(canonicalMetadataJSON(t)), &metadata); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	metadata[assemblyready.MetaVideoExtradataSHA256] = kernelmedia.NVENCVideoExtradataSHA256
	blob, err := json.Marshal(metadata)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if _, ready, _ := assemblyReadinessFromMetadataJSON(string(blob)); !ready {
		t.Fatal("a row measured with the certified NVENC lane must be assembly_ready")
	}
	metadata[assemblyready.MetaVideoExtradataSHA256] = "0556bdf2" + strings.Repeat("0", 56)
	blob, err = json.Marshal(metadata)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if _, ready, _ := assemblyReadinessFromMetadataJSON(string(blob)); ready {
		t.Fatal("a foreign avcC must not be assembly_ready")
	}
}

func TestOperatorAssemblyReadySQLMirrorsTheContract(t *testing.T) {
	expr := operatorAssemblyReadySQL("m")
	for _, want := range []string{
		"m.media_type = 'video'",
		"video_probe", "video_codec", "video_profile", "video_level",
		"video_width", "video_height", "video_pix_fmt", "video_fps",
		"video_sar", "video_time_base", "video_color_range",
		"video_extradata_sha256", "video_gop_aligned",
		"video_first_frame_keyframe", "video_closed_gop",
		kernelmedia.CanonicalVideoExtradataSHA256,
		kernelmedia.NVENCVideoExtradataSHA256,
	} {
		if !strings.Contains(expr, want) {
			t.Fatalf("predicate missing %q: %s", want, expr)
		}
	}
	if strings.Contains(expr, "video_probe\") + \" = ''") {
		t.Fatalf("predicate must require a probe marker: %s", expr)
	}
}

func TestAssemblyReadyRejectsNonCanonicalDimensions(t *testing.T) {
	var metadata map[string]string
	if err := json.Unmarshal([]byte(canonicalMetadataJSON(t)), &metadata); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	metadata[assemblyready.MetaVideoWidth] = "1280"
	blob, err := json.Marshal(metadata)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if _, ready, _ := assemblyReadinessFromMetadataJSON(string(blob)); ready {
		t.Fatal("1280-wide row must not be assembly_ready")
	}
}
