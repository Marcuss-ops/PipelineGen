package audio

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
)

// ValidateFixedAudioCertificates gates the fixed-playback original-audio
// windows of one result against probed source certificates (ticket #123).
//
// It is pure and side-effect-free: no render, no audio compile, no remote
// enqueue. When no certificates are present the gate stays in shadow mode so
// compositions without a prober keep their historical behaviour; as soon as
// certificates are supplied, every original-clip window must be proven or the
// whole audio compile is refused before any expensive work starts.
func ValidateFixedAudioCertificates(result contract.GenerateResult, requireResolved bool) (*audio.AudioReceipt, error) {
	if len(result.AudioCertificates) == 0 {
		return nil, nil
	}
	windows := make([]audio.FixedAudioWindow, 0, len(result.Scenes))
	for _, scene := range result.Scenes {
		if scene.FixedPlayback == nil {
			continue
		}
		policy := scene.FixedPlayback.Normalize()
		clipID := scene.Audio.ClipAssetID
		startMS := scene.FixedPlaybackSourceInMS()
		endMS := scene.FixedPlaybackSourceOutMS()
		if policy.UseFullClip && endMS <= startMS {
			if cert, ok := result.AudioCertificates[clipID]; ok {
				endMS = cert.AvailableEndCanonicalSamples() * 1000 / audio.CanonicalAudioSampleRate
			}
		}
		windows = append(windows, audio.FixedAudioWindow{
			SceneID:     scene.ID,
			ClipID:      clipID,
			SourceInMS:  startMS,
			SourceOutMS: endMS,
			AudioMode:   string(policy.AudioMode),
			Resolved:    true,
		})
	}
	if len(windows) == 0 {
		return nil, nil
	}
	raw, err := json.Marshal(windows)
	if err != nil {
		return nil, fmt.Errorf("fixed audio gate: marshal window plan: %w", err)
	}
	plan := audio.AudioPlan{Revision: digest.SHA256Bytes(raw), Windows: windows}
	report := audio.GateFixedAudioWindows(plan, result.AudioCertificates, requireResolved)
	if !report.Valid {
		parts := make([]string, 0, len(report.Violations))
		for _, violation := range report.Violations {
			parts = append(parts, violation.Error())
		}
		return nil, fmt.Errorf("fixed audio gate refused %d window(s): %s", len(report.Violations), strings.Join(parts, "; "))
	}
	if report.Deferred {
		return nil, fmt.Errorf("fixed audio gate: unresolved TTS-dependent windows at gate 2")
	}
	return report.Receipt, nil
}
