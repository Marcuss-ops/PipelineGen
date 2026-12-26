package finaljob

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

func clipResult(t *testing.T, tmp string) *contract.GenerateResult {
	t.Helper()
	audioPath := filepath.Join(tmp, "final_audio.m4a")
	if err := os.WriteFile(audioPath, []byte("audio"), 0o644); err != nil {
		t.Fatal(err)
	}
	renderA := filepath.Join(tmp, "renderA.mp4")
	renderB := filepath.Join(tmp, "renderB.mp4")
	for _, p := range []string{renderA, renderB} {
		if err := os.WriteFile(p, []byte("video-"+filepath.Base(p)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	timeline := &capabilityaudio.CanonicalTimeline{
		Version:    "v1",
		DurationUS: 10_000_000,
		Segments: []capabilityaudio.TimelineSegment{
			{ID: "chapter-01", Index: 0, TimelineStartUS: 0, DurationUS: 5_000_000,
				VideoSegments: []capabilityaudio.VideoSegment{{
					AssetID: "clip-a", SourceInUS: 0, SourceDurationUS: 5_000_000,
					TimelineOffsetUS: 0, TimelineDurationUS: 5_000_000,
				}},
				AudioIntents: []capabilityaudio.AudioIntent{{
					Mode: capabilityaudio.AudioClip, ClipAssetID: "clip-a", SourceInUS: 0,
					TimelineOffsetUS: 0, TimelineDurationUS: 5_000_000,
				}}},
			{ID: "chapter-02", Index: 1, TimelineStartUS: 5_000_000, DurationUS: 5_000_000,
				VideoSegments: []capabilityaudio.VideoSegment{{
					AssetID: "clip-b", SourceInUS: 1000, SourceDurationUS: 5_000_000,
					TimelineOffsetUS: 0, TimelineDurationUS: 5_000_000,
				}},
				AudioIntents: []capabilityaudio.AudioIntent{{
					Mode: capabilityaudio.AudioClip, ClipAssetID: "clip-b", SourceInUS: 1000,
					TimelineOffsetUS: 5_000_000, TimelineDurationUS: 5_000_000,
				}}},
		},
	}
	return &contract.GenerateResult{
		AudioOutput: contract.AudioOutput{
			CanonicalTimeline: timeline,
			FinalAudio:        &contract.FinalAudioReference{Path: audioPath, DurationUS: 10_000_000},
		},
		LocalizedRenders: []contract.LocalizedRenderResult{
			{SceneID: "chapter-02", ClipID: "clip-b", SourceInUS: 1000, Status: "RENDERED", LocalPath: renderB, DurationUS: 5_000_000},
			{SceneID: "chapter-01", ClipID: "clip-a", SourceInUS: 0, Status: "RENDERED", LocalPath: renderA, DurationUS: 5_000_000},
		},
	}
}

// TestAssembleClipPlanOrdersByTimeline pins ST-02: the join follows the
// canonical timeline, never the arrival order of the certified renders.
func TestAssembleClipPlanOrdersByTimeline(t *testing.T) {
	tmp := t.TempDir()
	result := clipResult(t, tmp)
	placements, err := AssembleClipPlan(result)
	if err != nil {
		t.Fatalf("AssembleClipPlan() error = %v", err)
	}
	if len(placements) != 2 {
		t.Fatalf("placements = %d, want 2", len(placements))
	}
	if placements[0].ClipID != "clip-a" || placements[1].ClipID != "clip-b" {
		t.Fatalf("order = [%s, %s], want [clip-a, clip-b]", placements[0].ClipID, placements[1].ClipID)
	}
	if placements[0].SceneID != "chapter-01" || placements[1].SceneID != "chapter-02" {
		t.Fatalf("scene order = [%s, %s]", placements[0].SceneID, placements[1].SceneID)
	}
}

// TestAssembleClipPlanKeepsRepeatedClipPlacements: a clip reused by two
// segments must appear twice in the join. Deduping by (clip, source_in) cut
// the assembled video short and -shortest then truncated the narration.
func TestAssembleClipPlanKeepsRepeatedClipPlacements(t *testing.T) {
	tmp := t.TempDir()
	result := clipResult(t, tmp)
	// Make chapter-02 reuse the clip of chapter-01.
	seg := &result.CanonicalTimeline.Segments[1]
	seg.VideoSegments[0].AssetID = "clip-a"
	seg.VideoSegments[0].SourceInUS = 0
	seg.AudioIntents[0].ClipAssetID = "clip-a"
	seg.AudioIntents[0].SourceInUS = 0
	placements, err := AssembleClipPlan(result)
	if err != nil {
		t.Fatalf("AssembleClipPlan() error = %v", err)
	}
	if len(placements) != 2 {
		t.Fatalf("placements = %d, want 2 (a repeated clip must not be dropped)", len(placements))
	}
	if placements[0].ClipID != "clip-a" || placements[1].ClipID != "clip-a" {
		t.Fatalf("clips = [%s, %s], want [clip-a, clip-a]", placements[0].ClipID, placements[1].ClipID)
	}
}

// TestAssembleClipPlanFailsClosedOnMissingRender: a placement without a
// certified render is a hard error, never a silently shorter video.
func TestAssembleClipPlanFailsClosedOnMissingRender(t *testing.T) {
	tmp := t.TempDir()
	result := clipResult(t, tmp)
	result.LocalizedRenders = result.LocalizedRenders[:1]
	if _, err := AssembleClipPlan(result); err == nil {
		t.Fatal("AssembleClipPlan() accepted a timeline placement without a certified render")
	}
}

// TestCanAssembleRefusesOverlays: the local clip assembler never joins a plan
// that still needs overlay composition.
func TestCanAssembleRefusesOverlays(t *testing.T) {
	tmp := t.TempDir()
	result := clipResult(t, tmp)
	submitter := NewLocalClipSubmitter(LocalClipFinalizerConfig{FFmpegPath: "ffmpeg", TempRoot: tmp})
	if !submitter.CanAssemble(result) {
		t.Fatal("clip-only result must be assemblable")
	}
	result.OverlayPlan = &capmodel.OverlayPlan{Items: make([]capmodel.OverlayItem, 1)}
	if submitter.CanAssemble(result) {
		t.Fatal("result with overlay items must not be locally assembled")
	}
}

// TestCanAssembleRefusesNonClipVoiceoverSegment: mixed plans with narration
// scenes that carry no ClipAssetID must fall back to the remote Master instead
// of being skipped by AssembleClipPlan and truncated by ffmpeg -shortest.
func TestCanAssembleRefusesNonClipVoiceoverSegment(t *testing.T) {
	tmp := t.TempDir()
	result := clipResult(t, tmp)
	result.CanonicalTimeline.Segments = append(result.CanonicalTimeline.Segments, capabilityaudio.TimelineSegment{
		ID: "nar-01", Index: 2, TimelineStartUS: 10_000_000, DurationUS: 5_000_000,
		AudioIntents: []capabilityaudio.AudioIntent{{
			Mode: capabilityaudio.AudioVoiceover, TimelineOffsetUS: 10_000_000, TimelineDurationUS: 5_000_000,
		}},
	})
	submitter := NewLocalClipSubmitter(LocalClipFinalizerConfig{FFmpegPath: "ffmpeg", TempRoot: tmp})
	if submitter.CanAssemble(result) {
		t.Fatal("result with non-clip voiceover segment must not be locally assembled")
	}
}

// TestLocalSubmitFinalJobReturnsCertifiedReceipt pins the receipt contract:
// the assembled file is hashed and measured, and the status is SUCCEEDED.
func TestLocalSubmitFinalJobReturnsCertifiedReceipt(t *testing.T) {
	tmp := t.TempDir()
	result := clipResult(t, tmp)
	var capturedArgs []string
	submitter := NewLocalClipSubmitter(LocalClipFinalizerConfig{
		FFmpegPath: "ffmpeg", TempRoot: tmp,
		Runner: func(_ context.Context, name string, args ...string) error {
			capturedArgs = append([]string{name}, args...)
			out := args[len(args)-1]
			return os.WriteFile(out, []byte("assembled-mp4"), 0o644)
		},
	})
	receipt, err := submitter.SubmitFinalJob(context.Background(), "run-xyz", contract.GenerateRequest{FinalJob: true}, result)
	if err != nil {
		t.Fatalf("SubmitFinalJob() error = %v", err)
	}
	if receipt.Status != "SUCCEEDED" || receipt.JobID != "local-run-xyz" {
		t.Fatalf("receipt = %+v", receipt)
	}
	if receipt.SHA256 == "" || receipt.ArtifactSizeBytes != int64(len("assembled-mp4")) {
		t.Fatalf("receipt identity missing: %+v", receipt)
	}
	joined := strings.Join(capturedArgs, " ")
	if !strings.Contains(joined, "-c:v copy") || !strings.Contains(joined, "-c:a copy") {
		t.Fatalf("assembler must stream-copy both streams: %s", joined)
	}
	if _, err := os.Stat(receipt.ArtifactPath); err != nil {
		t.Fatalf("assembled artifact missing: %v", err)
	}
}

// TestCanAssembleAndPlanFromResolvedScenes mirrors the real runtime shape:
// CanonicalTimeline.Segments carries empty VideoSegments, while ResolvedScenes
// carries the actual visual bindings. CanonicalTimeline segment durations stay
// authoritative (post-segment 52s -> 40s), and narration longer than a clip
// tiles the certified render instead of truncating or freezing.
func TestCanAssembleAndPlanFromResolvedScenes(t *testing.T) {
	tmp := t.TempDir()
	audioPath := filepath.Join(tmp, "final_audio.m4a")
	renderA := filepath.Join(tmp, "renderA.mp4")
	renderB := filepath.Join(tmp, "renderB.mp4")
	for _, p := range []string{audioPath, renderA, renderB} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	result := &contract.GenerateResult{
		AudioOutput: contract.AudioOutput{
			CanonicalTimeline: &capabilityaudio.CanonicalTimeline{
				Version:    "v1",
				DurationUS: 100_000_000,
				Segments: []capabilityaudio.TimelineSegment{
					{ID: "post-01", Index: 0, TimelineStartUS: 0, DurationUS: 40_000_000,
						AudioIntents: []capabilityaudio.AudioIntent{{Mode: capabilityaudio.AudioClip, ClipAssetID: "clip-a", TimelineDurationUS: 40_000_000}}},
					{ID: "nar-01", Index: 1, TimelineStartUS: 40_000_000, DurationUS: 60_000_000,
						AudioIntents: []capabilityaudio.AudioIntent{{Mode: capabilityaudio.AudioVoiceover, TimelineDurationUS: 60_000_000}}},
				},
			},
			FinalAudio: &contract.FinalAudioReference{Path: audioPath, DurationUS: 100_000_000},
		},
		ResolvedScenes: []contract.ResolvedScene{
			{ID: "post-01", Index: 0, TimelineStartUS: 0, DurationUS: 52_000_000,
				VideoSegments: []capabilityaudio.VideoSegment{{AssetID: "clip-a", SourceDurationUS: 52_000_000, TimelineDurationUS: 52_000_000}}},
			{ID: "nar-01", Index: 1, TimelineStartUS: 52_000_000, DurationUS: 60_000_000,
				VideoSegments: []capabilityaudio.VideoSegment{{AssetID: "clip-b", SourceDurationUS: 60_000_000, TimelineDurationUS: 60_000_000}}},
		},
		LocalizedRenders: []contract.LocalizedRenderResult{
			{SceneID: "ep-a", ClipID: "clip-a", SourceInUS: 0, Status: "RENDERED", LocalPath: renderA, DurationUS: 52_000_000},
			{SceneID: "post-01", ClipID: "clip-a", SourceInUS: 0, Status: "RENDERED", LocalPath: renderA, DurationUS: 40_000_000},
			{SceneID: "nar-01", ClipID: "clip-b", SourceInUS: 0, Status: "RENDERED", LocalPath: renderB, DurationUS: 25_000_000},
		},
	}
	submitter := NewLocalClipSubmitter(LocalClipFinalizerConfig{FFmpegPath: "ffmpeg", TempRoot: tmp})
	ok, reason := submitter.CanAssembleReason(result)
	if !ok {
		t.Fatalf("CanAssembleReason() = false (%s), want true", reason)
	}
	placements, err := AssembleClipPlan(result)
	if err != nil {
		t.Fatalf("AssembleClipPlan() error = %v", err)
	}
	// post-01: 40s (prefers scene-matched 40s render over 52s)
	// nar-01:  60s tiled from 25s render -> 25s + 25s + 10s
	if len(placements) != 4 {
		t.Fatalf("placements = %d (%+v), want 4", len(placements), placements)
	}
	if placements[0].SceneID != "post-01" || placements[0].Duration != 40_000_000 || placements[0].Render.DurationUS != 40_000_000 {
		t.Fatalf("placements[0] = %+v, want post-01 40s scene-matched render", placements[0])
	}
	var sum int64
	for _, p := range placements {
		sum += p.Duration
	}
	if sum != 100_000_000 {
		t.Fatalf("total placement duration = %d, want 100000000", sum)
	}
	if placements[1].OffsetUS != 40_000_000 || placements[2].Duration != 25_000_000 || placements[3].Duration != 10_000_000 {
		t.Fatalf("tiling = %+v", placements[1:])
	}
}

// TestCanAssembleAndPlanBorrowsPostSegmentForNarration mirrors the v7 clip_only
// documentary shape: narration scene mafia1-c01 has no video_segments of its
// own, while finaljob-post-segment-mafia1-c01 immediately after carries the
// chapter's certified clips. Narration borrows those exact clips trimmed/tiled
// to match its canonical duration, keeping A/V sync exact.
func TestCanAssembleAndPlanBorrowsPostSegmentForNarration(t *testing.T) {
	tmp := t.TempDir()
	audioPath := filepath.Join(tmp, "final_audio.m4a")
	renderA := filepath.Join(tmp, "renderA.mp4")
	renderB := filepath.Join(tmp, "renderB.mp4")
	for _, p := range []string{audioPath, renderA, renderB} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	result := &contract.GenerateResult{
		AudioOutput: contract.AudioOutput{
			CanonicalTimeline: &capabilityaudio.CanonicalTimeline{
				Version:    "v1",
				DurationUS: 190_000_000,
				Segments: []capabilityaudio.TimelineSegment{
					{ID: "mafia1-c01", Index: 0, TimelineStartUS: 0, DurationUS: 70_000_000,
						AudioIntents: []capabilityaudio.AudioIntent{{Mode: capabilityaudio.AudioVoiceover, TimelineDurationUS: 70_000_000}}},
					{ID: "finaljob-post-segment-mafia1-c01", Index: 1, TimelineStartUS: 70_000_000, DurationUS: 120_000_000,
						AudioIntents: []capabilityaudio.AudioIntent{{Mode: capabilityaudio.AudioClip, ClipAssetID: "clip-a", TimelineDurationUS: 60_000_000}}},
				},
			},
			FinalAudio: &contract.FinalAudioReference{Path: audioPath, DurationUS: 190_000_000},
		},
		ResolvedScenes: []contract.ResolvedScene{
			{ID: "mafia1-c01", Index: 0, TimelineStartUS: 0, DurationUS: 70_000_000},
			{ID: "finaljob-post-segment-mafia1-c01", Index: 1, TimelineStartUS: 70_000_000, DurationUS: 120_000_000,
				VideoSegments: []capabilityaudio.VideoSegment{
					{AssetID: "clip-a", SourceDurationUS: 60_000_000, TimelineDurationUS: 60_000_000},
					{AssetID: "clip-b", SourceDurationUS: 60_000_000, TimelineDurationUS: 60_000_000},
				}},
		},
		LocalizedRenders: []contract.LocalizedRenderResult{
			{SceneID: "finaljob-post-segment-mafia1-c01", ClipID: "clip-a", SourceInUS: 0, Status: "RENDERED", LocalPath: renderA, DurationUS: 60_000_000},
			{SceneID: "finaljob-post-segment-mafia1-c01", ClipID: "clip-b", SourceInUS: 0, Status: "RENDERED", LocalPath: renderB, DurationUS: 60_000_000},
		},
	}
	submitter := NewLocalClipSubmitter(LocalClipFinalizerConfig{FFmpegPath: "ffmpeg", TempRoot: tmp})
	ok, reason := submitter.CanAssembleReason(result)
	if !ok {
		t.Fatalf("CanAssembleReason() = false (%s), want true", reason)
	}
	placements, err := AssembleClipPlan(result)
	if err != nil {
		t.Fatalf("AssembleClipPlan() error = %v", err)
	}
	// mafia1-c01: 60s clip-a + 10s clip-b = 70s
	// post:       60s clip-a + 60s clip-b = 120s
	if len(placements) != 4 {
		t.Fatalf("placements = %d (%+v), want 4", len(placements), placements)
	}
	var sum int64
	for _, p := range placements {
		sum += p.Duration
	}
	if sum != 190_000_000 {
		t.Fatalf("total = %d, want 190000000", sum)
	}
	if placements[0].Duration != 60_000_000 || placements[1].Duration != 10_000_000 || placements[2].OffsetUS != 70_000_000 {
		t.Fatalf("placements = %+v", placements)
	}
}

func argValue(args []string, flag string) (string, bool) {
	for i := 0; i < len(args)-1; i++ {
		if args[i] == flag {
			return args[i+1], true
		}
	}
	return "", false
}

// TestLocalSubmitFinalJobUsesCumulativeFrameGrid prevents the per-segment
// ceil() drift observed on mafia_ep01 (+0.42s), wack100_ep01 (+0.33s), and
// geo_ep01 (+0.79s): every trimmed segment must use an exact cumulative
// -frames:v count derived from the canonical timeline rather than -t <float>.
func TestLocalSubmitFinalJobUsesCumulativeFrameGrid(t *testing.T) {
	tmp := t.TempDir()
	audioPath := filepath.Join(tmp, "final_audio.m4a")
	renderA := filepath.Join(tmp, "renderA.mp4")
	for _, p := range []string{audioPath, renderA} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var segs []capabilityaudio.TimelineSegment
	var scenes []contract.ResolvedScene
	var renders []contract.LocalizedRenderResult
	var cursor int64
	// 15 non-frame-aligned narration durations interleaved with exact post-segments.
	voDurs := []int64{
		49_464_000, 38_304_000, 37_632_000, 41_520_000, 38_712_000,
		41_352_000, 41_424_000, 37_680_000, 36_792_000, 37_272_000,
		39_111_000, 40_010_000, 38_222_000, 37_555_000, 42_015_000,
	}
	for i, d := range voDurs {
		sid := "nar-" + string(rune('a'+i))
		segs = append(segs, capabilityaudio.TimelineSegment{
			ID: sid, Index: i, TimelineStartUS: cursor, DurationUS: d,
			VideoSegments: []capabilityaudio.VideoSegment{{AssetID: "clip-a", SourceDurationUS: d, TimelineDurationUS: d}},
		})
		renders = append(renders, contract.LocalizedRenderResult{
			SceneID: sid, ClipID: "clip-a", SourceInUS: 0, Status: "RENDERED", LocalPath: renderA, DurationUS: 60_000_000,
		})
		cursor += d
	}
	result := &contract.GenerateResult{
		AudioOutput: contract.AudioOutput{
			CanonicalTimeline: &capabilityaudio.CanonicalTimeline{Version: "v1", DurationUS: cursor, Segments: segs},
			FinalAudio:        &contract.FinalAudioReference{Path: audioPath, DurationUS: cursor},
		},
		ResolvedScenes:   scenes,
		LocalizedRenders: renders,
	}
	var totalFrames int64
	var trimCalls int
	submitter := NewLocalClipSubmitter(LocalClipFinalizerConfig{
		FFmpegPath: "ffmpeg", TempRoot: tmp,
		Runner: func(_ context.Context, _ string, args ...string) error {
			out := args[len(args)-1]
			if strings.Contains(filepath.Base(out), "seg_") {
				trimCalls++
				if _, hasT := argValue(args, "-t"); hasT {
					t.Fatalf("segment trim must not use floating -t: %v", args)
				}
				fcStr, ok := argValue(args, "-frames:v")
				if !ok {
					t.Fatalf("segment trim missing -frames:v: %v", args)
				}
				var fc int64
				for _, ch := range fcStr {
					fc = fc*10 + int64(ch-'0')
				}
				totalFrames += fc
				if vs, ok := argValue(args, "-vsync"); !ok || vs != "cfr" {
					t.Fatalf("segment trim missing -vsync cfr: %v", args)
				}
			}
			return os.WriteFile(out, []byte("ok"), 0o644)
		},
	})
	if _, err := submitter.SubmitFinalJob(context.Background(), "run-grid", contract.GenerateRequest{FinalJob: true}, result); err != nil {
		t.Fatalf("SubmitFinalJob() error = %v", err)
	}
	if trimCalls != len(voDurs) {
		t.Fatalf("trimCalls = %d, want %d", trimCalls, len(voDurs))
	}
	wantFrames := usToFrame(cursor)
	if totalFrames != wantFrames {
		t.Fatalf("cumulative emitted frames = %d, want exact %d (drift = %d frames)", totalFrames, wantFrames, totalFrames-wantFrames)
	}
}

// TestLocalSubmitFinalJobPadsShortRenderWithinOldTolerance verifies that a
// render 216ms shorter than its canonical segment (like geo_ep01 ep01-c25) is
// padded with tpad to the exact frame count instead of silently dropping 216ms.
func TestLocalSubmitFinalJobPadsShortRenderWithinOldTolerance(t *testing.T) {
	tmp := t.TempDir()
	audioPath := filepath.Join(tmp, "final_audio.m4a")
	renderA := filepath.Join(tmp, "renderA.mp4")
	for _, p := range []string{audioPath, renderA} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	result := &contract.GenerateResult{
		AudioOutput: contract.AudioOutput{
			CanonicalTimeline: &capabilityaudio.CanonicalTimeline{
				Version:    "v1",
				DurationUS: 33_216_000,
				Segments: []capabilityaudio.TimelineSegment{{
					ID: "ep01-c25", Index: 0, TimelineStartUS: 0, DurationUS: 33_216_000,
					VideoSegments: []capabilityaudio.VideoSegment{{AssetID: "clip-a", SourceDurationUS: 33_000_000, TimelineDurationUS: 33_216_000}},
				}},
			},
			FinalAudio: &contract.FinalAudioReference{Path: audioPath, DurationUS: 33_216_000},
		},
		LocalizedRenders: []contract.LocalizedRenderResult{{
			SceneID: "ep01-c25", ClipID: "clip-a", SourceInUS: 0, Status: "RENDERED", LocalPath: renderA, DurationUS: 33_000_000,
		}},
	}
	var sawTpad bool
	var gotFrames string
	submitter := NewLocalClipSubmitter(LocalClipFinalizerConfig{
		FFmpegPath: "ffmpeg", TempRoot: tmp,
		Runner: func(_ context.Context, _ string, args ...string) error {
			out := args[len(args)-1]
			if strings.Contains(filepath.Base(out), "seg_") {
				if vf, ok := argValue(args, "-vf"); ok && strings.Contains(vf, "tpad=") {
					sawTpad = true
				}
				gotFrames, _ = argValue(args, "-frames:v")
			}
			return os.WriteFile(out, []byte("ok"), 0o644)
		},
	})
	if _, err := submitter.SubmitFinalJob(context.Background(), "run-pad", contract.GenerateRequest{FinalJob: true}, result); err != nil {
		t.Fatalf("SubmitFinalJob() error = %v", err)
	}
	if !sawTpad {
		t.Fatal("expected short render (33.000s vs 33.216s) to be padded with tpad")
	}
	if gotFrames != "797" {
		t.Fatalf("got -frames:v=%q, want 797", gotFrames)
	}
}

// TestLocalSubmitFinalJobFillsInterSegmentGap verifies that a positive gap on
// the canonical timeline emits a freeze gap-filler so concat stays aligned.
func TestLocalSubmitFinalJobFillsInterSegmentGap(t *testing.T) {
	tmp := t.TempDir()
	audioPath := filepath.Join(tmp, "final_audio.m4a")
	renderA := filepath.Join(tmp, "renderA.mp4")
	for _, p := range []string{audioPath, renderA} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	result := &contract.GenerateResult{
		AudioOutput: contract.AudioOutput{
			CanonicalTimeline: &capabilityaudio.CanonicalTimeline{
				Version:    "v1",
				DurationUS: 10_500_000,
				Segments: []capabilityaudio.TimelineSegment{
					{ID: "s1", Index: 0, TimelineStartUS: 0, DurationUS: 5_000_000,
						VideoSegments: []capabilityaudio.VideoSegment{{AssetID: "clip-a", SourceDurationUS: 5_000_000, TimelineDurationUS: 5_000_000}}},
					{ID: "s2", Index: 1, TimelineStartUS: 5_500_000, DurationUS: 5_000_000,
						VideoSegments: []capabilityaudio.VideoSegment{{AssetID: "clip-a", SourceDurationUS: 5_000_000, TimelineDurationUS: 5_000_000}}},
				},
			},
			FinalAudio: &contract.FinalAudioReference{Path: audioPath, DurationUS: 10_500_000},
		},
		LocalizedRenders: []contract.LocalizedRenderResult{
			{SceneID: "s1", ClipID: "clip-a", SourceInUS: 0, Status: "RENDERED", LocalPath: renderA, DurationUS: 5_000_000},
			{SceneID: "s2", ClipID: "clip-a", SourceInUS: 0, Status: "RENDERED", LocalPath: renderA, DurationUS: 5_000_000},
		},
	}
	var gapFrames string
	submitter := NewLocalClipSubmitter(LocalClipFinalizerConfig{
		FFmpegPath: "ffmpeg", TempRoot: tmp,
		Runner: func(_ context.Context, _ string, args ...string) error {
			out := args[len(args)-1]
			if strings.Contains(filepath.Base(out), "gap_") {
				gapFrames, _ = argValue(args, "-frames:v")
			}
			return os.WriteFile(out, []byte("ok"), 0o644)
		},
	})
	if _, err := submitter.SubmitFinalJob(context.Background(), "run-gap", contract.GenerateRequest{FinalJob: true}, result); err != nil {
		t.Fatalf("SubmitFinalJob() error = %v", err)
	}
	if gapFrames != "12" {
		t.Fatalf("gap filler -frames:v=%q, want 12 (0.5s at 24fps)", gapFrames)
	}
}

// SL-15: listing h264_nvenc is not proof that -rc is accepted. The one-frame
// probe must reject that binary before the first real trim.
func TestProbeVideoEncodeProfileRejectsUnsupportedRC(t *testing.T) {
	fake := func(_ context.Context, _ string, args ...string) error {
		for _, arg := range args {
			if arg == "-rc" {
				return errors.New("Unrecognized option 'rc'")
			}
		}
		return nil
	}
	nvencArgs := []string{"-c:v", "h264_nvenc", "-rc", "vbr", "-cq", "20"}
	if err := probeVideoEncodeProfile(context.Background(), "ffmpeg", nvencArgs, fake); err == nil {
		t.Fatal("profile probe accepted a binary that rejects -rc")
	}
	if err := probeVideoEncodeProfile(context.Background(), "ffmpeg", []string{"-c:v", "libx264", "-crf", "20"}, fake); err != nil {
		t.Fatalf("CPU profile probe failed: %v", err)
	}
}
