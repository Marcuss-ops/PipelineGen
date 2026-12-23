package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
)

func TestVideoCertificateStoreRoundTripSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "media_certificates.db.sqlite")
	store, err := OpenVideoCertificateStore(path, zap.NewNop())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	facts := assemblyready.VideoFacts{
		StreamDuration:      1500 * time.Millisecond,
		FrameCount:          36,
		Codec:               "h264",
		Profile:             "high",
		Level:               40,
		HasBFrames:          0,
		Width:               1920,
		Height:              1080,
		PixelFormat:         "yuv420p",
		FPSNum:              24,
		FPSDen:              1,
		SARNum:              1,
		SARDen:              1,
		TimeBaseNum:         1,
		TimeBaseDen:         90000,
		ColorRange:          "tv",
		ColorSpace:          "bt709",
		ColorTransfer:       "bt709",
		ColorPrimaries:      "bt709",
		FieldOrder:          "progressive",
		ExtradataSHA256:     "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		GOPFrames:           0,
		GOPAligned:          true,
		FirstFrameKeyframe:  true,
		ClosedGOP:           true,
		FirstPacketPTSKnown: true,
		FirstPacketPTSTime:  0,
	}
	if err := store.Save(context.Background(), "key-1", facts); err != nil {
		t.Fatalf("save: %v", err)
	}
	// Missing key is a miss, not an error.
	if _, ok, err := store.Load(context.Background(), "missing"); err != nil || ok {
		t.Fatalf("missing key load = ok:%v err:%v, want miss/nil", ok, err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	reopened, err := OpenVideoCertificateStore(path, zap.NewNop())
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer func() { _ = reopened.Close() }()
	loaded, ok, err := reopened.Load(context.Background(), "key-1")
	if err != nil || !ok {
		t.Fatalf("load after restart = ok:%v err:%v, want hit", ok, err)
	}
	if loaded != facts {
		t.Fatalf("loaded facts = %+v, want %+v", loaded, facts)
	}
}
