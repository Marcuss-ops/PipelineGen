package overlayproject

// typing_sound.go places short key/carriage cues on the renderer's measured
// reveal frames. A generic entrance whoosh over the whole phrase is a
// different event (the phrases group) and is deliberately not substituted.

import (
	"fmt"
	"strings"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

const (
	overlayTypingCueDurationMS   int64 = 90
	overlayTypingDefaultMinGapMS int64 = 40
	overlayTypingMaxTicksPerSec  int   = 24
	overlayTypingPriority              = 4
)

// overlayTypingSFXCueWindows derives cue onset times from a read-only reveal
// schedule. Unknown frames, schedules without clusters and non-typewriter
// motions produce no cues; a fixed policy with a missing asset fails closed.
func overlayTypingSFXCues(req contract.GenerateRequest, plan *capmodel.OverlayPlan, familyPools map[string][]string) ([]overlaySFXCandidate, error) {
	mode := strings.ToLower(strings.TrimSpace(req.TypingSoundMode))
	if mode == "" || mode == "off" || strings.EqualFold(strings.TrimSpace(req.OverlaySFXMode), "off") || len(req.RevealSchedules) == 0 || plan == nil {
		return nil, nil
	}
	assetID := strings.TrimSpace(req.TypingSoundAssetID)
	if mode == "fixed" {
		if assetID == "" {
			return nil, fmt.Errorf("overlay typing SFX: fixed policy requires typing_sound_asset_id")
		}
	} else {
		pool := familyPools[string(scriptpkg.SFXFamilyTyping)]
		if len(pool) == 0 {
			// auto may skip; it must never fall back to whoosh/foley because
			// that would produce a non-typing click under a typing policy.
			return nil, nil
		}
		assetID = pool[0]
	}
	minGapMS := req.TypingSoundMinGapMS
	if minGapMS <= 0 {
		minGapMS = overlayTypingDefaultMinGapMS
	}
	maxTicks := req.TypingSoundMaxTicksSec
	if maxTicks <= 0 {
		maxTicks = overlayTypingMaxTicksPerSec
	}
	gapFromRateMS := int64(1000) / int64(maxTicks)
	if gapFromRateMS > minGapMS {
		minGapMS = gapFromRateMS
	}
	type visibleTypewriter struct {
		motionID string
		startMS  int64
		endMS    int64
	}
	visible := make(map[string]visibleTypewriter, len(plan.Items))
	for i := range plan.Items {
		item := &plan.Items[i]
		visible[item.ID] = visibleTypewriter{motionID: item.MotionID, startMS: item.StartMs, endMS: item.EndMs}
		segments, ok := item.Segments()
		if !ok {
			continue
		}
		for index := range segments {
			segment := segments[index]
			// RenderingGen exposes chain leaves as <chain-id>:seg<index>.
			// Match that stable renderer identity so measured reveal schedules
			// can target the actual typewriter leaf instead of the container.
			visualID := fmt.Sprintf("%s:seg%d", item.ID, index)
			visible[visualID] = visibleTypewriter{
				motionID: segment.MotionID,
				startMS:  segment.StartUS / 1000,
				endMS:    (segment.StartUS + segment.DurationUS + 999) / 1000,
			}
		}
	}
	cues := make([]overlaySFXCandidate, 0, len(req.RevealSchedules))
	for _, schedule := range req.RevealSchedules {
		item, found := visible[schedule.VisualID]
		if !found {
			continue
		}
		if strings.TrimSpace(schedule.PlanFingerprint) == "" || schedule.PlanFingerprint != plan.Fingerprint {
			return nil, fmt.Errorf("overlay typing SFX: visual %q reveal schedule fingerprint does not match the sealed plan", schedule.VisualID)
		}
		motion := strings.ToLower(strings.TrimSpace(item.motionID))
		if !strings.Contains(motion, "typewriter") {
			continue
		}
		if schedule.MotionID != "" && strings.ToLower(strings.TrimSpace(schedule.MotionID)) != motion {
			return nil, fmt.Errorf("overlay typing SFX: visual %q reveal motion %q does not match sealed motion %q", schedule.VisualID, schedule.MotionID, item.motionID)
		}
		fpsNum, fpsDen := schedule.FPSNum, schedule.FPSDen
		if fpsNum <= 0 || fpsDen <= 0 || plan.FPSNum <= 0 || plan.FPSDen <= 0 {
			return nil, fmt.Errorf("overlay typing SFX: visual %q reveal schedule has no canonical frame rate", schedule.VisualID)
		}
		if fpsNum != plan.FPSNum || fpsDen != plan.FPSDen {
			return nil, fmt.Errorf("overlay typing SFX: visual %q reveal frame rate %d/%d does not match sealed plan %d/%d", schedule.VisualID, fpsNum, fpsDen, plan.FPSNum, plan.FPSDen)
		}
		lastMS := int64(-1) << 30
		lastFrame := int64(-1)
		for _, cluster := range schedule.Clusters {
			if cluster.VisualID != "" && cluster.VisualID != schedule.VisualID {
				return nil, fmt.Errorf("overlay typing SFX: visual %q reveal cluster belongs to %q", schedule.VisualID, cluster.VisualID)
			}
			if cluster.Frame < 0 || cluster.Frame <= lastFrame {
				continue
			}
			lastFrame = cluster.Frame
			atMS := cluster.Frame * 1000 * int64(fpsDen) / int64(fpsNum)
			if atMS < item.startMS || atMS >= item.endMS || atMS-lastMS < minGapMS {
				continue
			}
			lastMS = atMS
			cues = append(cues, overlaySFXCandidate{
				intent: scriptpkg.SoundEffectIntent{
					AssetID:    assetID,
					AtMS:       atMS,
					DurationMS: overlayTypingCueDurationMS,
					GainDB:     typingGain(req),
				},
				priority:  overlayTypingPriority,
				generated: true,
			})
		}
	}
	return cues, nil
}

func typingGain(req contract.GenerateRequest) float64 {
	if req.TypingSoundGainDB != nil {
		return *req.TypingSoundGainDB
	}
	return OverlaySFXCueGainDB
}
