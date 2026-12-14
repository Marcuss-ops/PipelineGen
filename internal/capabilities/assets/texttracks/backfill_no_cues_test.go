package texttracks

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset/detail"
)

// Ticket 06 (2026-12-13): a transcript with text but no timed cues was saved
// READY, so every rvXDnJoCgn4 clip looked subtitle-ready and the preflight
// refused it later. A transcript without cues is not a subtitle source.
func TestTryAcquire_DoesNotStoreReadyTranscriptWithoutCues(t *testing.T) {
	whisper := &stubWhisper{result: detail.TranscriptResult{
		Text:             "a man walks into the room and says nothing usable",
		DetectedLanguage: "en",
	}}
	acquirer, err := NewAcquireService(&stubSubtitles{}, whisper, zap.NewNop())
	if err != nil {
		t.Fatalf("NewAcquireService: %v", err)
	}
	repo := newFakeRepo()
	cues := &cueWriterStub{}
	svc := &BackfillService{repo: repo, cues: cues, acquirer: acquirer, log: zap.NewNop()}

	dir := t.TempDir()
	clipPath := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(clipPath, []byte("fake"), 0o644); err != nil {
		t.Fatalf("write clip: %v", err)
	}
	item := windowTestAsset("yt_rvXDnJoCgn4_247_257_v1", 247, 10*time.Second, true)
	item.SetLocalPath(clipPath)

	if _, err := svc.tryAcquire(context.Background(), item, BackfillOptions{
		Source: "youtube", SourceLanguage: "en", TextKind: detail.TextTrackTranscript,
	}); err != nil {
		t.Fatalf("tryAcquire: %v", err)
	}
	if len(repo.tracks) != 1 {
		t.Fatalf("persisted tracks = %d, want 1", len(repo.tracks))
	}
	for _, track := range repo.tracks {
		if track.Status == detail.TextTrackReady {
			t.Fatalf("a transcript with zero cues was stored READY: %+v", track.Status)
		}
		if track.Status != detail.TextTrackFailed {
			t.Fatalf("status = %q, want FAILED", track.Status)
		}
	}
	if cues.calls != 0 {
		t.Fatalf("cue writes = %d, want 0", cues.calls)
	}
}
