package audio

import (
	"fmt"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
)

// ValidateAudioLayerSeparation checks the compiled plan for unauthorised
// overlaps between TTS voiceover and original clip audio and enforces the
// VOICEOVER_ONLY policy:
//   - with MixVoiceoverOnly every remaining clip event must be protected or
//     stock original audio, and an existing clip track must not be empty;
//   - a voiceover interval may overlap an unprotected clip event only when
//     the plan explicitly uses MixVoiceoverWithDuckedClip;
//   - an overlap with protected/stock original audio is reported as a layer
//     error as well, because the two voices must not play together.
func ValidateAudioLayerSeparation(plan capabilityaudio.CompiledAudioPlan) error {
	voEvents, clipEvents, clipTrackPresent := planLayerEvents(plan)
	if plan.MixPolicy == capabilityaudio.MixVoiceoverOnly {
		if clipTrackPresent && len(clipEvents) == 0 {
			return fmt.Errorf("AUDIO_LAYER_EMPTY_CLIP_TRACK mix_policy=%s keeps a clip track without protected events", plan.MixPolicy)
		}
		for _, ev := range clipEvents {
			if !isProtectedOriginalEvent(ev) {
				return fmt.Errorf("AUDIO_LAYER_UNPROTECTED_CLIP event=%s asset=%s start=%.3fs duration=%.3fs survives mix_policy=%s",
					ev.EventID, ev.AssetID, usToSeconds(ev.TimelineStartUS), usToSeconds(ev.DurationUS), plan.MixPolicy)
			}
		}
	}
	for _, vo := range voEvents {
		for _, clip := range clipEvents {
			if !intervalsOverlap(vo.TimelineStartUS, vo.DurationUS, clip.TimelineStartUS, clip.DurationUS) {
				continue
			}
			if isProtectedOriginalEvent(clip) && plan.MixPolicy == capabilityaudio.MixVoiceoverWithDuckedClip {
				continue
			}
			if !isProtectedOriginalEvent(clip) && plan.MixPolicy == capabilityaudio.MixVoiceoverWithDuckedClip {
				// The explicit ducked-clip policy authorises the overlap.
				continue
			}
			return fmt.Errorf("AUDIO_LAYER_OVERLAP voiceover=%s clip=%s asset=%s overlap_start=%.3fs overlap_duration=%.3fs mix_policy=%s",
				vo.EventID, clip.EventID, clip.AssetID,
				usToSeconds(absStart(vo, clip)),
				usToSeconds(overlapDuration(vo, clip)),
				plan.MixPolicy)
		}
	}
	return nil
}

// ValidateFixedMediaAudioCoverage proves that every fixed no_voiceover scene
// has its own protected original audio event with positive duration in the
// compiled plan and receives no voiceover event.
func ValidateFixedMediaAudioCoverage(timeline capabilityaudio.CanonicalTimeline, plan capabilityaudio.CompiledAudioPlan) error {
	_, clipEvents, _ := planLayerEvents(plan)
	voEvents, _, _ := planLayerEvents(plan)
	for _, segment := range timeline.Segments {
		if !segment.FixedMedia {
			continue
		}
		start := segment.TimelineStartUS
		end := start + segment.DurationUS
		covered := false
		for _, clip := range clipEvents {
			if !isProtectedOriginalEvent(clip) || clip.DurationUS <= 0 {
				continue
			}
			if clip.TimelineStartUS < end && start < clip.TimelineStartUS+clip.DurationUS {
				covered = true
				break
			}
		}
		if !covered {
			return fmt.Errorf("FIXED_MEDIA_AUDIO_MISSING segment=%s start=%.3fs duration=%.3fs has no protected original audio event",
				segment.ID, usToSeconds(start), usToSeconds(segment.DurationUS))
		}
		for _, vo := range voEvents {
			if intervalsOverlap(vo.TimelineStartUS, vo.DurationUS, start, segment.DurationUS) {
				return fmt.Errorf("FIXED_MEDIA_VOICEOVER_OVERLAP segment=%s voiceover=%s start=%.3fs overlap=%.3fs",
					segment.ID, vo.EventID, usToSeconds(start), usToSeconds(overlapDuration(
						capabilityaudio.AudioEvent{TimelineStartUS: start, DurationUS: segment.DurationUS}, vo)))
			}
		}
	}
	return nil
}

func planLayerEvents(plan capabilityaudio.CompiledAudioPlan) (voEvents, clipEvents []capabilityaudio.AudioEvent, clipTrackPresent bool) {
	if len(plan.Tracks) == 0 {
		for _, ev := range plan.Events {
			switch ev.Type {
			case capabilityaudio.EventVoiceover:
				voEvents = append(voEvents, ev)
			case capabilityaudio.EventClip:
				clipEvents = append(clipEvents, ev)
			}
		}
		return voEvents, clipEvents, false
	}
	for _, track := range plan.Tracks {
		switch track.Role {
		case capabilityaudio.TrackVoiceover:
			for _, ev := range track.Events {
				if ev.Type == capabilityaudio.EventVoiceover {
					voEvents = append(voEvents, ev)
				}
			}
		case capabilityaudio.TrackClipAudio:
			clipTrackPresent = true
			for _, ev := range track.Events {
				if ev.Type == capabilityaudio.EventClip {
					clipEvents = append(clipEvents, ev)
				}
			}
		}
	}
	return voEvents, clipEvents, clipTrackPresent
}

func isProtectedOriginalEvent(ev capabilityaudio.AudioEvent) bool {
	return ev.Type == capabilityaudio.EventClip && (ev.ProtectedOriginalAudio || ev.StockOriginalAudio) && ev.UseOriginalAudio
}

func intervalsOverlap(aStart, aDuration, bStart, bDuration int64) bool {
	if aDuration <= 0 || bDuration <= 0 {
		return false
	}
	return aStart < bStart+bDuration && bStart < aStart+aDuration
}

func overlapDuration(a, b capabilityaudio.AudioEvent) int64 {
	start := maxInt64(a.TimelineStartUS, b.TimelineStartUS)
	end := minInt64(a.TimelineStartUS+a.DurationUS, b.TimelineStartUS+b.DurationUS)
	if end <= start {
		return 0
	}
	return end - start
}

func absStart(a, b capabilityaudio.AudioEvent) int64 {
	return maxInt64(a.TimelineStartUS, b.TimelineStartUS)
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func usToSeconds(us int64) float64 {
	return float64(us) / 1e6
}
