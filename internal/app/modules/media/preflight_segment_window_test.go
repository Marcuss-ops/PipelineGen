package media

import (
	"context"
	"os"
	"strings"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

type segmentWindowProber struct{ ok bool }

func (p segmentWindowProber) ProbeClip(context.Context, string) error {
	if p.ok {
		return nil
	}
	return os.ErrNotExist
}

type segmentWindowAudio struct {
	path       string
	durationUS int64
}

func (a segmentWindowAudio) ResolveClipAudioAsset(context.Context, string) (capabilityaudio.ResolvedAudioAsset, error) {
	return capabilityaudio.ResolvedAudioAsset{Path: a.path, DurationUS: a.durationUS}, nil
}

// TestPreflightRejectsOutOfRangeNoVoiceoverSegmentDuration is the ingress
// regression for ticket 2026-12-03-gratteri-v6-fixed-clip-duration-window:
// a no_voiceover segment declaring 70,800ms against a 49,002ms source must be
// rejected by /api/script/preflight, long before TTS or COMPILING_AUDIO.
func TestPreflightRejectsOutOfRangeNoVoiceoverSegmentDuration(t *testing.T) {
	path := t.TempDir() + "/clip-originale-21.m4a"
	if err := os.WriteFile(path, []byte("audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	adapter := &preflightAdapter{
		clipProber:           segmentWindowProber{ok: true},
		clipAudioAssetSource: segmentWindowAudio{path: path, durationUS: 49_002_000},
	}
	req := scriptgen.GenerateRequest{
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{{
			ID: "clip-originale-21", NoVoiceover: true,
			ClipIDs: []string{"vuqdEtl_gd0_main_02_part01"}, DurationMS: 70_800,
		}}},
	}

	result := adapter.Run(context.Background(), req)
	if !result.HasFailures() || !strings.Contains(result.Error(), "exceeds original audio duration 49002ms") {
		t.Fatalf("70,800ms window must fail preflight against the 49,002ms source: %v", result.Error())
	}

	// The v6 workaround (an explicit in-range duration) certifies.
	req.ScriptParams.Segments[0].DurationMS = 49_002
	if result := adapter.Run(context.Background(), req); result.HasFailures() {
		t.Fatalf("in-range explicit duration must pass preflight: %v", result.Error())
	}
}

// Ticket 10: a narrated clip segment's duration_ms becomes its cut window
// (ApplySegmentClipBindings), so the same source bound must be enforced. The
// 2026-12-06 failure applied a 65,200ms window to a 60,000ms clip and only
// surfaced in COMPILING_AUDIO because preflight checked no_voiceover only.
func TestPreflightRejectsOutOfRangeNarratedSegmentDuration(t *testing.T) {
	path := t.TempDir() + "/clip-originale-01.m4a"
	if err := os.WriteFile(path, []byte("audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	adapter := &preflightAdapter{
		clipProber:           segmentWindowProber{ok: true},
		clipAudioAssetSource: segmentWindowAudio{path: path, durationUS: 60_000_000},
	}
	req := scriptgen.GenerateRequest{
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{{
			ID:         "clip-originale-01",
			ClipIDs:    []string{"yt_R4cvKf7y3e8_531_591_v1"},
			DurationMS: 65_200,
		}}},
	}

	result := adapter.Run(context.Background(), req)
	failure := result.Error()
	if !result.HasFailures() || !strings.Contains(failure, "exceeds original audio duration 60000ms") {
		t.Fatalf("65,200ms narrated window must fail preflight against the 60,000ms source: %v", failure)
	}
	if !strings.Contains(failure, "yt_R4cvKf7y3e8_531_591_v1") {
		t.Fatalf("the failure must name the offending clip: %v", failure)
	}

	req.ScriptParams.Segments[0].DurationMS = 60_000
	if result := adapter.Run(context.Background(), req); result.HasFailures() {
		t.Fatalf("in-range narrated duration must pass preflight: %v", result.Error())
	}
}

// Ticket 07: a plan whose speech text cannot reach the declared runtime is
// rejected at ingress, with the estimate, the range and the contributors named.
func TestPreflightRejectsDurationOutsideDeclaredRange(t *testing.T) {
	adapter := &preflightAdapter{}
	req := scriptgen.GenerateRequest{
		SourceLanguage: "it",
		ScriptParams: scriptpkg.ScriptSpec{
			MinDurationMS: 35 * 60_000,
			MaxDurationMS: 50 * 60_000,
			Segments:      []scriptpkg.ScriptSegment{{ID: "contesto-01", TargetWords: 100}},
		},
	}
	result := adapter.Run(context.Background(), req)
	if !result.HasFailures() || !strings.Contains(result.Error(), "duration") {
		t.Fatalf("a 40-second plan must fail a 35-50 minute contract: %v", result.Error())
	}
	if !strings.Contains(result.Error(), "contesto-01") {
		t.Fatalf("the failure must name the contributing scene: %v", result.Error())
	}

	// A speech budget inside the range satisfies the contract. The narrated
	// duration_ms is an editorial window, not synthesized audio (see
	// EstimateRequestDuration), so 6,000 words at 150 wpm is the 40-minute
	// speech budget the estimator must accept here.
	req.ScriptParams.Segments[0] = scriptpkg.ScriptSegment{ID: "contesto-01", TargetWords: 6000}
	if result := adapter.Run(context.Background(), req); result.HasFailures() {
		t.Fatalf("a 40-minute speech budget must pass the 35-50 minute contract: %v", result.Error())
	}
}
