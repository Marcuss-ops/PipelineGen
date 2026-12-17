package gencore

import (
	"errors"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestValidateActualVoiceoverVisualCoverage(t *testing.T) {
	tests := []struct {
		name     string
		scene    scriptpkg.SpecScene
		wantCode string
		wantErr  bool
	}{
		{
			name: "measured TTS exceeds clip window",
			scene: scriptpkg.SpecScene{ID: "cap-intro", Bindings: scriptpkg.SceneBindings{
				Voiceover: &scriptpkg.VoiceoverBinding{Status: "completed", DurationMs: 12000},
				Clip:      &scriptpkg.ClipBinding{ClipID: "clip-1", StartMs: 0, EndMs: 10000, DurationMs: 10000},
			}},
			wantCode: "LOCALIZED_RENDER_WINDOW_EXCEEDS_CLIP",
			wantErr:  true,
		},
		{
			name: "clip window covers measured TTS",
			scene: scriptpkg.SpecScene{ID: "scene-1", Bindings: scriptpkg.SceneBindings{
				Voiceover: &scriptpkg.VoiceoverBinding{Status: "completed", DurationMs: 10000},
				Clips: []scriptpkg.ClipBinding{
					{ClipID: "clip-1", DurationMs: 4000},
					{ClipID: "clip-2", DurationMs: 6000},
				},
			}},
		},
		{
			name: "stock window is checked",
			scene: scriptpkg.SpecScene{ID: "scene-stock", Bindings: scriptpkg.SceneBindings{
				Voiceover: &scriptpkg.VoiceoverBinding{Status: "completed", DurationMs: 9000},
				Stock:     &scriptpkg.StockBinding{AssetID: "stock-1", DurationMs: 8000},
			}},
			wantCode: "LOCALIZED_RENDER_WINDOW_EXCEEDS_CLIP",
			wantErr:  true,
		},
		{
			name: "video binding without certified duration fails closed",
			scene: scriptpkg.SpecScene{ID: "scene-unknown", Bindings: scriptpkg.SceneBindings{
				Voiceover: &scriptpkg.VoiceoverBinding{Status: "completed", DurationMs: 3000},
				Clip:      &scriptpkg.ClipBinding{ClipID: "clip-unknown"},
			}},
			wantCode: "VIDEO_WINDOW_UNCERTIFIED",
			wantErr:  true,
		},
		{
			name: "narration without bound video is unaffected",
			scene: scriptpkg.SpecScene{ID: "voiceover-only", Bindings: scriptpkg.SceneBindings{
				Voiceover: &scriptpkg.VoiceoverBinding{Status: "completed"},
			}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateActualVoiceoverVisualCoverage(scriptpkg.SpecSceneOutput{Scenes: []scriptpkg.SpecScene{tt.scene}})
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantCode != "" {
				var coverageErr *actualVisualCoverageError
				if !errors.As(err, &coverageErr) {
					t.Fatalf("error type = %T, want *actualVisualCoverageError", err)
				}
				if coverageErr.Code != tt.wantCode {
					t.Fatalf("error code = %q, want %q", coverageErr.Code, tt.wantCode)
				}
			}
		})
	}
}
