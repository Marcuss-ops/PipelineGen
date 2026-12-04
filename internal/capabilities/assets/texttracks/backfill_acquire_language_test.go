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

func TestTryAcquire_RejectsLowConfidenceMisdetectedLanguage(t *testing.T) {
	confidence := 0.43
	whisper := &stubWhisper{result: detail.TranscriptResult{
		Text: "No, inmediatamente", DetectedLanguage: "es", Confidence: &confidence,
	}}
	acquirer, err := NewAcquireService(&stubSubtitles{}, whisper, zap.NewNop())
	if err != nil {
		t.Fatalf("NewAcquireService: %v", err)
	}
	repo := newFakeRepo()
	svc := &BackfillService{repo: repo, cues: &cueWriterStub{}, acquirer: acquirer, log: zap.NewNop()}

	dir := t.TempDir()
	clipPath := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(clipPath, []byte("fake"), 0o644); err != nil {
		t.Fatalf("write clip: %v", err)
	}
	item := windowTestAsset("yt_abc123_8_12_v1", 8, 4*time.Second, true)
	item.SetLocalPath(clipPath)

	_, err = svc.tryAcquire(context.Background(), item, BackfillOptions{
		Source: "youtube", SourceLanguage: "it", TextKind: detail.TextTrackTranscript,
	})
	if err == nil {
		t.Fatal("low-confidence es detection must not be persisted as the Italian source")
	}
	if len(repo.tracks) != 0 {
		t.Fatalf("persisted tracks = %d, want 0", len(repo.tracks))
	}
}
