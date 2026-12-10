package usecase

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	youtubetypes "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/dto"
	ytmetadata "github.com/Marcuss-ops/PipelineGen/internal/capabilities/youtube/metadata"
)

// A silent B-roll/stock placement has neither audio nor a transcript
// obligation. The pipeline must skip Whisper, the synchronous Ollama analysis
// and the translation fan-out, while still committing and uploading the clip.
func TestExecute_VisualOnlyClipSkipsTextWork(t *testing.T) {
	realPath := filepath.Join(t.TempDir(), "yt_visual_only_0_4_v1.mp4")
	require.NoError(t, os.WriteFile(realPath, []byte("fake video bytes"), 0o644))

	transcriber := &countingTranscriber{text: "must not be used"}
	writer := &fanoutRecordingWriter{}
	fanout := &fakeMaterializeFanOut{}

	core, media, metadata, observability := validProcessSegmentDeps()
	metadata.LocalizedWriter = writer
	// A non-nil zero-value analyzer is enough to prove the branch never calls
	// it: AnalyzeClip would dereference its nil builder and fail this test.
	metadata.MetadataService = &ytmetadata.MetadataService{}
	core.Cache = &alwaysHitCache{item: &youtubetypes.ExtractItem{
		Filename:      "yt_visual_only_0_4_v1.mp4",
		Duration:      4,
		ContentSHA256: "visual-only-hash",
		DriveFileID:   "visual-only-drive-file",
		LocalPath:     realPath,
	}}
	media.TextTrackResolver = &TextTrackResolver{
		Repo:        noRowsRepo{},
		Subtitles:   noSubtitleFetcher{},
		Transcriber: transcriber,
		Log:         zap.NewNop(),
	}
	media.MaterializeFanOut = fanout

	uc := NewProcessYouTubeSegmentFromSubBundles(core, media, metadata, observability)
	// Reproduce the real stock batch payload: the clip keeps its source audio
	// for the editor and is declared as a stock placement.
	keepAudio := true
	requireTranscript := false
	out, err := uc.Execute(context.Background(), youtubetypes.ProcessSegmentCommand{
		VideoID:                "yt_visual_only",
		OutDir:                 t.TempDir(),
		Segment:                youtubetypes.Segment{Start: "0:00", End: "0:04", Name: "Visual", Category: "stock"},
		KeepAudio:              &keepAudio,
		RequireTranscriptReady: &requireTranscript,
	})
	require.NoError(t, err)
	require.Equal(t, "processed", out.Status, "a silent clip is complete, not text-missing")
	require.Equal(t, 1, writer.calls, "the clip must still commit")
	require.Empty(t, writer.tracks, "a silent clip has no text track to persist")
	require.Zero(t, transcriber.calls, "Whisper must not run for a silent clip")
	require.Empty(t, fanout.calls, "a silent clip has no translation fan-out")
}

// Stock placements keep source audio in the payload, so keep_audio alone is
// not a reliable mute signal. category="stock" is the canonical marker used by
// the B-roll batches.
func TestIsVisualOnlyClipRecognisesStockCategoryWithAudio(t *testing.T) {
	core, media, metadata, observability := validProcessSegmentDeps()
	uc := NewProcessYouTubeSegmentFromSubBundles(core, media, metadata, observability)

	keepAudio := true
	cmd := youtubetypes.ProcessSegmentCommand{
		Segment:   youtubetypes.Segment{Category: "stock"},
		KeepAudio: &keepAudio,
	}
	if !uc.isVisualOnlyClip(cmd) {
		t.Fatal("category=stock must enable the visual-only fast path even with keep_audio=true")
	}

	cmd.Segment.Category = "interview"
	if uc.isVisualOnlyClip(cmd) {
		t.Fatal("a non-stock clip with keep_audio=true is not visual-only")
	}
}

// A mixed job (stock + interview segments) must not lose the stock category
// when the extraction orchestrator builds each per-segment command.
func TestBuildSegmentCommandKeepsStockPolicyInMixedJob(t *testing.T) {
	core, media, metadata, observability := validProcessSegmentDeps()
	uc := NewProcessYouTubeSegmentFromSubBundles(core, media, metadata, observability)

	keepAudio := true
	req := &youtubetypes.ExtractRequest{
		URL:       "https://www.youtube.com/watch?v=h3DQGJ1AfR0",
		KeepAudio: &keepAudio,
		Segments: []youtubetypes.Segment{
			{Start: "00:51:00", End: "00:51:04", Category: "stock"},
			{Start: "00:51:04", End: "00:51:08", Category: "interview"},
		},
	}

	stockCmd := buildSegmentCommand(req, req.Segments[0], 0, "vid", t.TempDir(), "", "", "", keepAudio, nil)
	if !uc.isVisualOnlyClip(stockCmd) {
		t.Fatal("the stock segment in a mixed job must keep the visual-only fast path")
	}

	interviewCmd := buildSegmentCommand(req, req.Segments[1], 1, "vid", t.TempDir(), "", "", "", keepAudio, nil)
	if uc.isVisualOnlyClip(interviewCmd) {
		t.Fatal("the interview segment in a mixed job must keep text acquisition")
	}
}

// The global transcript policy is authoritative: an operator who requires text
// for every clip never gets the silent fast path by omitting the request flag.
func TestIsVisualOnlyClipHonoursTheGlobalTranscriptPolicy(t *testing.T) {
	core, media, metadata, observability := validProcessSegmentDeps()
	observability.RequireTranscriptReady = true
	uc := NewProcessYouTubeSegmentFromSubBundles(core, media, metadata, observability)

	keepAudio := false
	cmd := youtubetypes.ProcessSegmentCommand{KeepAudio: &keepAudio}
	if uc.isVisualOnlyClip(cmd) {
		t.Fatal("a global RequireTranscriptReady policy must disable the visual-only fast path")
	}

	requireTranscript := false
	cmd.RequireTranscriptReady = &requireTranscript
	if !uc.isVisualOnlyClip(cmd) {
		t.Fatal("an explicit require_transcript_ready=false must enable the visual-only fast path")
	}
}
