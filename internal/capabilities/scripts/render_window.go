package scriptgeneration

import "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"

// renderWindowGOPMS is the certified GOP boundary at 24 fps: 48 frames =
// 2,000 ms. A bounded window is rounded UP to this grid so the render ends on a
// keyframe and the produced fragment stays packet-copyable.
const renderWindowGOPMS int64 = 2_000

// narratedRenderWindowMS is the render window a narration-covered scene
// actually uses. scene.DurationUS is sealed by scene_ready_wait BEFORE the
// localized render is enqueued, so the worker can render exactly that window
// instead of the whole source clip and its excess frames being discarded later.
//
// It returns 0 (no bound) for fixed-media cutaways and native clips: those play
// the source with its own audio and have no narration duration to honour.
// narratedRenderUnitWindowMS is the bound for ONE render unit of a scene. A
// scene fanned out over several clips owns several windows whose durations are
// not the scene duration, so only the single-unit shape is bounded here.
func narratedRenderUnitWindowMS(scene contract.Scene, units int) int64 {
	if units != 1 {
		return 0
	}
	return narratedRenderWindowMS(scene)
}

// sceneRenderWindowMS is the pointer-safe form used by the voiceover worker,
// whose item carries *contract.Scene.
func sceneRenderWindowMS(scene *contract.Scene) int64 {
	if scene == nil {
		return 0
	}
	return narratedRenderWindowMS(*scene)
}

func narratedRenderWindowMS(scene contract.Scene) int64 {
	if scene.NativeClip || scene.ExecutionMode.Normalize().IsFixedMedia() {
		return 0
	}
	us := scene.DurationUS
	if us <= 0 {
		us = scene.DurationMS * 1000
	}
	if us <= 0 {
		return 0
	}
	ms := (us + 999) / 1000
	return ((ms + renderWindowGOPMS - 1) / renderWindowGOPMS) * renderWindowGOPMS
}
