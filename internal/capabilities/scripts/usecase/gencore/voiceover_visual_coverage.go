package gencore

import (
	"fmt"
	"strings"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

type actualVisualCoverageError struct {
	Code        string
	SceneID     string
	RequiredMS  int64
	AvailableMS int64
	FailureKind string
}

func (e *actualVisualCoverageError) Error() string {
	if e.Code == "TTS_DURATION_UNCERTIFIED" {
		return fmt.Sprintf("%s: scene %q has a completed voiceover without a measured duration; %s failure", e.Code, e.SceneID, e.FailureKind)
	}
	if e.Code == "VIDEO_WINDOW_UNCERTIFIED" {
		return fmt.Sprintf("%s: scene %q has voiceover duration %d ms but its bound video window has no certified duration; %s failure", e.Code, e.SceneID, e.RequiredMS, e.FailureKind)
	}
	return fmt.Sprintf("%s: scene %q requires %d ms of video for measured TTS, but bound video covers %d ms; bind sufficient authorized footage or revise the scene before rendering; %s failure", e.Code, e.SceneID, e.RequiredMS, e.AvailableMS, e.FailureKind)
}

// validateActualVoiceoverVisualCoverage is the post-TTS gate for fixed video
// bindings. The preflight estimate cannot certify a render window because TTS
// duration varies by provider, voice and language. This check uses the measured
// duration attached by the voiceover processor and runs before the generation
// result can authorize dependent render jobs.
func validateActualVoiceoverVisualCoverage(spec scriptpkg.SpecSceneOutput) error {
	for _, scene := range spec.Scenes {
		vo := scene.Bindings.Voiceover
		if vo == nil || !strings.EqualFold(strings.TrimSpace(vo.Status), "completed") {
			continue
		}
		availableMS, hasVideo, certified := sceneVideoDurationMS(scene.Bindings)
		if !hasVideo {
			continue
		}
		if vo.DurationMs <= 0 {
			return &actualVisualCoverageError{Code: "TTS_DURATION_UNCERTIFIED", SceneID: scene.ID, FailureKind: "deterministic contract"}
		}
		if !certified {
			return &actualVisualCoverageError{Code: "VIDEO_WINDOW_UNCERTIFIED", SceneID: scene.ID, RequiredMS: vo.DurationMs, FailureKind: "deterministic contract"}
		}
		if vo.DurationMs > availableMS {
			return &actualVisualCoverageError{Code: "LOCALIZED_RENDER_WINDOW_EXCEEDS_CLIP", SceneID: scene.ID, RequiredMS: vo.DurationMs, AvailableMS: availableMS, FailureKind: "deterministic contract"}
		}
	}
	return nil
}

func sceneVideoDurationMS(bindings scriptpkg.SceneBindings) (durationMS int64, hasVideo, certified bool) {
	clips := bindings.Clips
	if len(clips) == 0 && bindings.Clip != nil {
		clips = []scriptpkg.ClipBinding{*bindings.Clip}
	}
	if len(clips) > 0 {
		hasVideo = true
		for _, clip := range clips {
			clipDuration := clip.DurationMs
			if clipDuration <= 0 && clip.EndMs > clip.StartMs {
				clipDuration = clip.EndMs - clip.StartMs
			}
			if clipDuration <= 0 || durationMS+clipDuration < durationMS {
				return 0, true, false
			}
			durationMS += clipDuration
		}
		return durationMS, true, true
	}
	if stock := bindings.Stock; stock != nil && (strings.TrimSpace(stock.AssetID) != "" || strings.TrimSpace(stock.DriveLink) != "") {
		stockDurationMS := stock.DurationMs
		if stockDurationMS <= 0 && stock.EndMs > stock.StartMs {
			stockDurationMS = stock.EndMs - stock.StartMs
		}
		return stockDurationMS, true, stockDurationMS > 0
	}
	return 0, false, false
}
