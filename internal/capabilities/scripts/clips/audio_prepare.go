package clips

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	scriptaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/pkg/concurrent"
)

// MergeAudioCompileTimings re-asserts the subtimings that the compile
// boundary cannot measure itself.
//
// CompileCanonicalAudioPlanAudioOnly* returns its OWN scriptaudio.AudioCompileTimings
// (it probes the timeline/plan phases it owns). Assigning that value straight
// over the struct also replaces ClipAudioPrepareMS with the compile's probe
// window, which made the reported clip_audio_prepare_ms a near-zero constant
// even when PrepareClipAudioAssets had just spent tens of seconds
// materializing clip audio. The prepare measured here is the OWNER of that
// subtiming, so it is re-applied after the compile returns.
func MergeAudioCompileTimings(compiled scriptaudio.AudioCompileTimings, measuredClipPrepareMS int64) scriptaudio.AudioCompileTimings {
	compiled.ClipAudioPrepareMS = measuredClipPrepareMS
	return compiled
}

// clipAudioPrepareConcurrency bounds the clip-audio materialization pool. The
// resolutions are object-store/network I/O, not CPU work, so the pool is
// deliberately deeper than the former serial loop while still bounded: one
// plan cannot open an unbounded number of streams at once.
const clipAudioPrepareConcurrency = 8

// PrepareClipAudioAssets seals the physical source audio contract before the
// canonical timeline is compiled. VOICEOVER_DUCKED_CLIP cannot be compiled
// from a Drive URL or a semantic clip ID: the renderer needs a verified local
// file. Existing local paths are reused; missing paths are materialized once
// through the optional clip resolver.
//
// Resolution runs as a bounded fan-out. The IDs are known before any TTS
// finishes, so waiting for one clip before starting the next was pure latency:
// every independent clip was serialized behind the previous download. The
// scene/projection mutation below stays single-threaded and in declaration
// order, so the compiled plan is byte-identical to the serial version.
// ClipAudioFact is the immutable, per-clip outcome of materialization: the
// verified local path and the original-audio duration the renderer will use.
// It carries facts only — never scene state — so the owner of a scene can apply
// them without sharing the document that produced them.
type ClipAudioFact struct {
	AudioPath       string
	DurationUS      int64
	VideoDurationUS int64
	// ApplyWindow marks a fact produced by the resolver: its duration must be
	// validated against the scene window. A caller-supplied path that already
	// existed is a path fact only and must not be re-windowed.
	ApplyWindow bool
}

// ClipAudioSnapshot is the single producer's output. The master audio phase
// and the overlay plan branch each consume the same snapshot and apply it to
// their own document, so clips are resolved and probed ONCE per run while both
// branches keep byte-identical timing.
type ClipAudioSnapshot struct {
	facts map[string]ClipAudioFact
}

// Facts returns the number of materialized clip facts (diagnostics/tests).
func (s *ClipAudioSnapshot) Facts() int {
	if s == nil {
		return 0
	}
	return len(s.facts)
}

// ApplyTo projects the snapshot onto one document. It performs no I/O and
// consults no resolver: every value comes from the facts already resolved.
func (s *ClipAudioSnapshot) ApplyTo(result *contract.GenerateResult) error {
	if s == nil || result == nil {
		return nil
	}
	for i := range result.Scenes {
		scene := &result.Scenes[i]
		clips := scene.Clips
		if len(clips) == 0 && scene.Clip != nil {
			clips = []*contract.ClipReference{scene.Clip}
		}
		for _, clip := range clips {
			if clip == nil || strings.TrimSpace(clip.ID) == "" || !SceneUsesClipAudio(*scene, clip.ID) {
				continue
			}
			fact, ok := s.facts[clip.ID]
			if !ok {
				continue
			}
			switch {
			case fact.AudioPath == "":
				return fmt.Errorf("scene %s clip %s audio materialized to an empty path", scene.ID, clip.ID)
			case !fact.ApplyWindow:
				clip.AudioPath = fact.AudioPath
			case scene.ExecutionMode.IsFixedMedia():
				clip.AudioPath = fact.AudioPath
				if err := ApplyFixedPlaybackWindow(scene, clip, fact.DurationUS, fact.VideoDurationUS); err != nil {
					return fmt.Errorf("scene %s clip %s fixed playback validation failed: %w", scene.ID, clip.ID, err)
				}
			default:
				clip.AudioPath = fact.AudioPath
				// The resolver measured the physical asset: fill the duration the
				// binding could not know (verbatim segment without duration_ms).
				if clip.DurationUS <= 0 && fact.DurationUS > 0 {
					clip.DurationUS = fact.DurationUS
					clip.Duration = float64(fact.DurationUS) / 1e6
				}
				// An estimated window is not an editorial cut: when the speech
				// outlasts the clip, show the whole clip and let the narration
				// freeze its last frame. An explicit caller window keeps failing
				// closed on an overrun instead.
				if clip.SourceWindowEstimated && fact.DurationUS > 0 && clip.SourceOutMS*1000 > fact.DurationUS {
					clip.SourceOutMS = fact.DurationUS / 1000
				}
				if err := ClampClipAudioRanges(scene, clip.ID, fact.DurationUS); err != nil {
					return fmt.Errorf("scene %s clip %s audio duration validation failed: %w", scene.ID, clip.ID, err)
				}
			}
		}
	}
	for i := range result.Scenes {
		if result.Scenes[i].ExecutionMode.IsFixedMedia() {
			if err := RebuildFixedMediaTiming(&result.Scenes[i]); err != nil {
				return fmt.Errorf("scene %s fixed playback timing rebuild failed: %w", result.Scenes[i].ID, err)
			}
		}
	}
	return nil
}

// PrepareClipAudioSnapshot resolves and probes the physical clip audio exactly
// once and returns the immutable facts. It never mutates the document.
//
// Resolution runs as a bounded fan-out. The IDs are known before any TTS
// finishes, so waiting for one clip before starting the next was pure latency:
// every independent clip was serialized behind the previous download.
func PrepareClipAudioSnapshot(ctx context.Context, result *contract.GenerateResult, source contract.ClipAudioAssetSource, policy capabilityaudio.AudioMixPolicy) (*ClipAudioSnapshot, int64, error) {
	if result == nil {
		return nil, 0, nil
	}
	needsOriginalClipAudio := false
	for i := range result.Scenes {
		scene := result.Scenes[i]
		clips := scene.Clips
		if len(clips) == 0 && scene.Clip != nil {
			clips = []*contract.ClipReference{scene.Clip}
		}
		for _, clip := range clips {
			if clip != nil && sceneNeedsClipAudio(scene, clip.ID, policy) {
				needsOriginalClipAudio = true
				break
			}
		}
		if needsOriginalClipAudio {
			break
		}
	}
	if !needsOriginalClipAudio {
		return nil, 0, nil
	}
	started := time.Now()

	// Collect the clips that actually need the resolver. The serial validation
	// stays here, before any goroutine starts, so wiring errors keep failing
	// before I/O is issued.
	type clipAudioPrepareTask struct {
		scene *contract.Scene
		clip  *contract.ClipReference
		fixed bool
	}
	snapshot := &ClipAudioSnapshot{facts: make(map[string]ClipAudioFact)}
	var tasks []clipAudioPrepareTask
	for i := range result.Scenes {
		scene := &result.Scenes[i]
		clips := scene.Clips
		if len(clips) == 0 && scene.Clip != nil {
			clips = []*contract.ClipReference{scene.Clip}
		}
		for _, clip := range clips {
			if clip == nil || strings.TrimSpace(clip.ID) == "" || !sceneNeedsClipAudio(*scene, clip.ID, policy) {
				continue
			}
			fixed := scene.ExecutionMode.IsFixedMedia()
			if fixed && source == nil {
				return nil, 0, fmt.Errorf("scene %s fixed media clip %s requires an original audio source", scene.ID, clip.ID)
			}
			path := strings.TrimSpace(clip.AudioPath)
			if path == "" {
				path = strings.TrimSpace(clip.Path)
			}
			if path != "" && !fixed {
				if _, err := os.Stat(path); err == nil {
					snapshot.facts[clip.ID] = ClipAudioFact{AudioPath: path}
					continue
				}
				// A caller may already have supplied the canonical path while
				// running without a resolver (for example, an audio-only
				// renderer that owns validation). Preserve that explicit path;
				// resolver-backed production flows still materialize and verify
				// missing files below.
				if source == nil {
					snapshot.facts[clip.ID] = ClipAudioFact{AudioPath: path}
					continue
				}
			}
			if source == nil {
				return nil, 0, fmt.Errorf("scene %s clip %s requires original audio, but clip materializer is not wired", scene.ID, clip.ID)
			}
			tasks = append(tasks, clipAudioPrepareTask{scene: scene, clip: clip, fixed: fixed})
		}
	}

	if len(tasks) > 0 {
		// Resolve each distinct clip once. A clip referenced by two scenes is
		// one download; the first declaration supplies the error context.
		unique := make([]string, 0, len(tasks))
		firstTask := make(map[string]clipAudioPrepareTask, len(tasks))
		for _, task := range tasks {
			if _, exists := firstTask[task.clip.ID]; exists {
				continue
			}
			firstTask[task.clip.ID] = task
			unique = append(unique, task.clip.ID)
		}

		type clipAudioResolution struct {
			resolved capabilityaudio.ResolvedAudioAsset
			err      error
		}
		resolutions := make([]clipAudioResolution, len(unique))
		slots := make(chan struct{}, clipAudioPrepareConcurrency)
		var wg sync.WaitGroup
		for i, clipID := range unique {
			i, clipID := i, clipID
			wg.Add(1)
			concurrent.SafeGo("prepare-clip-audio-"+clipID, func() {
				defer wg.Done()
				select {
				case slots <- struct{}{}:
					defer func() { <-slots }()
				case <-ctx.Done():
					resolutions[i].err = ctx.Err()
					return
				}
				resolved, err := source.ResolveClipAudioAsset(ctx, clipID)
				if err != nil {
					task := firstTask[clipID]
					resolutions[i].err = fmt.Errorf("scene %s clip %s audio materialization failed: %w", task.scene.ID, clipID, err)
					return
				}
				if strings.TrimSpace(resolved.Path) == "" {
					task := firstTask[clipID]
					resolutions[i].err = fmt.Errorf("scene %s clip %s audio materialized to an empty path", task.scene.ID, clipID)
					return
				}
				if _, statErr := os.Stat(resolved.Path); statErr != nil {
					task := firstTask[clipID]
					resolutions[i].err = fmt.Errorf("scene %s clip %s materialized audio is not readable: %w", task.scene.ID, clipID, statErr)
					return
				}
				resolutions[i].resolved = resolved
			})
		}
		wg.Wait()
		// Report the first failure in scene/clip declaration order, exactly as
		// the serial loop did, rather than the first goroutine to finish.
		for _, resolution := range resolutions {
			if resolution.err != nil {
				return nil, 0, resolution.err
			}
		}

		resolvedByID := make(map[string]capabilityaudio.ResolvedAudioAsset, len(unique))
		for i, clipID := range unique {
			resolvedByID[clipID] = resolutions[i].resolved
		}
		for _, task := range tasks {
			resolved := resolvedByID[task.clip.ID]
			if strings.TrimSpace(resolved.Path) == "" {
				// A SafeGo panic leaves the slot empty; fail closed instead of
				// writing an unusable path into the plan.
				return nil, 0, fmt.Errorf("scene %s clip %s audio materialized to an empty path", task.scene.ID, task.clip.ID)
			}
			snapshot.facts[task.clip.ID] = ClipAudioFact{
				AudioPath:       resolved.Path,
				DurationUS:      resolved.DurationUS,
				VideoDurationUS: resolved.VideoDurationUS,
				ApplyWindow:     true,
			}
		}
	}
	return snapshot, time.Since(started).Milliseconds(), nil
}

// PrepareClipAudioAssets seals the physical source audio contract before the
// canonical timeline is compiled. VOICEOVER_DUCKED_CLIP cannot be compiled
// from a Drive URL or a semantic clip ID: the renderer needs a verified local
// file. Existing local paths are reused; missing paths are materialized once
// through the optional clip resolver, then projected onto the document.
func PrepareClipAudioAssets(ctx context.Context, result *contract.GenerateResult, source contract.ClipAudioAssetSource, policy capabilityaudio.AudioMixPolicy) (int64, error) {
	snapshot, elapsedMS, err := PrepareClipAudioSnapshot(ctx, result, source, policy)
	if err != nil {
		return 0, err
	}
	if err := snapshot.ApplyTo(result); err != nil {
		return 0, err
	}
	return elapsedMS, nil
}

// ClampClipAudioRanges reconciles provider metadata with the bytes actually
// materialized. Clip registries can contain rounded/optimistic durations; the
// audio renderer must never be asked for a source range beyond the local file.
func ClampClipAudioRanges(scene *contract.Scene, clipID string, durationUS int64) error {
	needsProbe := false
	for _, intent := range scene.AudioIntents {
		if intent.Mode == capabilityaudio.AudioClip && intent.ClipAssetID == clipID && intent.SourceDurationUS > 0 {
			needsProbe = true
		}
	}
	if scene.Audio.Mode == capabilityaudio.AudioClip && scene.Audio.ClipAssetID == clipID && scene.Audio.SourceDurationUS > 0 {
		needsProbe = true
	}
	if !needsProbe {
		return nil
	}
	if durationUS <= 0 {
		return nil
	}
	clamp := func(intent *capabilityaudio.AudioIntent) {
		if intent == nil || intent.Mode != capabilityaudio.AudioClip || intent.ClipAssetID != clipID {
			return
		}
		available := durationUS - intent.SourceInUS
		if available <= 0 {
			return
		}
		if intent.SourceDurationUS > available {
			intent.SourceDurationUS = available
		}
	}
	for i := range scene.AudioIntents {
		clamp(&scene.AudioIntents[i])
	}
	clamp(&scene.Audio)
	return nil
}

func ApplyFixedPlaybackWindow(scene *contract.Scene, clip *contract.ClipReference, sourceDurationUS int64, measuredVideoDurationUS ...int64) error {
	if scene == nil || clip == nil || scene.FixedPlayback == nil {
		return fmt.Errorf("fixed playback policy is missing")
	}
	if sourceDurationUS <= 0 {
		return fmt.Errorf("original audio duration is unknown")
	}
	// Do NOT call Normalize() here: it fabricates a 5s editorial window for
	// an all-zero policy, which would silently turn the "complete source"
	// sentinel into a 5,000ms trim and reject clips longer than that. Only
	// the audio-mode default belongs to this resolution step.
	playback := *scene.FixedPlayback
	if playback.AudioMode == "" {
		playback.AudioMode = scriptpkg.FixedPlaybackOriginalClip
	}
	startUS := playback.SourceInMS * 1000
	endUS := playback.SourceOutMS * 1000
	if endUS == 0 {
		endUS = sourceDurationUS
	}
	// A declared window longer than the certified source is normalized to the
	// whole source. This is what makes microclip intros viable: the editor may
	// write 10 s, the renderer honestly uses the 2.8 s that exist, and the job
	// is not refused for an editorial length choice (2026-12-23).
	if startUS >= sourceDurationUS || endUS > sourceDurationUS {
		startUS = 0
		endUS = sourceDurationUS
	}
	if startUS < 0 || endUS <= startUS {
		return fmt.Errorf("source window [%d,%d]ms is structurally invalid", playback.SourceInMS, playback.SourceOutMS)
	}
	playbackEndUS := endUS
	if playback.UseFullClip {
		// Video and embedded audio streams can have different physical ends.
		// Keep the complete video window on its own duration while limiting
		// source audio to the probed audio stream; the renderer pads the short
		// audio tail with silence instead of reading beyond the audio packets.
		if len(measuredVideoDurationUS) > 0 {
			playbackEndUS = measuredVideoDurationUS[0]
		}
		if playbackEndUS <= startUS {
			playbackEndUS = scene.DurationUS
		}
		if playbackEndUS <= startUS {
			playbackEndUS = clip.DurationUS
		}
		if playbackEndUS <= startUS {
			playbackEndUS = endUS
		}
	}
	clip.SourceInMS = playback.SourceInMS
	clip.SourceOutMS = (playbackEndUS + 999) / 1000
	for i := range scene.AudioIntents {
		intent := &scene.AudioIntents[i]
		if intent.Mode == capabilityaudio.AudioClip && intent.ClipAssetID == clip.ID {
			intent.SourceInUS = startUS
			intent.SourceDurationUS = endUS - startUS
			intent.TimelineDurationUS = playbackEndUS - startUS
		}
	}
	if scene.Audio.Mode == capabilityaudio.AudioClip && scene.Audio.ClipAssetID == clip.ID {
		scene.Audio.SourceInUS = startUS
		scene.Audio.SourceDurationUS = endUS - startUS
		scene.Audio.TimelineDurationUS = playbackEndUS - startUS
	}
	// The caller rebuilds the complete ordered projection after every fixed
	// clip has been resolved. Rebuilding here would reject a valid two-clip
	// section while the later clip is still awaiting its certified duration.
	return nil
}

// RebuildFixedMediaTiming seals the ordered fixed-media projection after all
// original-audio durations are known. Every clip keeps the policy's source
// window, while TimelineOffsetUS makes the clips consecutive in declaration
// order and scene duration is the exact sum of their selected windows.
func RebuildFixedMediaTiming(scene *contract.Scene) error {
	if scene == nil || !scene.ExecutionMode.IsFixedMedia() {
		return nil
	}
	clips := scene.Clips
	if len(clips) == 0 && scene.Clip != nil {
		clips = []*contract.ClipReference{scene.Clip}
	}
	if len(clips) == 0 {
		return fmt.Errorf("no fixed-media clips")
	}
	silent := scene.FixedPlayback != nil && scene.FixedPlayback.Normalize().AudioMode == scriptpkg.FixedPlaybackSilence
	var offsetUS int64
	for _, clip := range clips {
		if clip == nil || strings.TrimSpace(clip.ID) == "" {
			return fmt.Errorf("fixed-media clip id is required")
		}
		if clip.SourceInMS < 0 || clip.SourceOutMS <= clip.SourceInMS {
			return fmt.Errorf("clip %s has no resolved source window", clip.ID)
		}
		windowUS := (clip.SourceOutMS - clip.SourceInMS) * 1000
		// A silent fixed section carries no audio intent, so the clip window
		// may still be the whole physical asset (or be re-hydrated from the
		// catalog at full length). The authored source_out_ms is authoritative:
		// without this clamp the outro can claim a 53s canonical duration while
		// the render is bounded to its 12s window, and the final job rejects
		// the mismatch. A zero source_out_ms keeps the complete-clip sentinel,
		// so only an explicit window is applied here.
		if scene.FixedPlayback != nil && scene.FixedPlayback.SourceOutMS > scene.FixedPlayback.SourceInMS {
			if policyUS := (scene.FixedPlayback.SourceOutMS - scene.FixedPlayback.SourceInMS) * 1000; policyUS > 0 && policyUS < windowUS {
				windowUS = policyUS
			}
		}
		if !silent {
			matched := false
			for i := range scene.AudioIntents {
				intent := &scene.AudioIntents[i]
				if intent.Mode != capabilityaudio.AudioClip || intent.ClipAssetID != clip.ID {
					continue
				}
				intent.SourceInUS = clip.SourceInMS * 1000
				if scene.FixedPlayback == nil || !scene.FixedPlayback.UseFullClip || intent.SourceDurationUS <= 0 {
					intent.SourceDurationUS = windowUS
				}
				intent.TimelineOffsetUS = offsetUS
				intent.TimelineDurationUS = windowUS
				intent.UseOriginalAudio = true
				intent.ProtectedOriginalAudio = true
				intent.GainDB = 0
				matched = true
			}
			if !matched {
				return fmt.Errorf("clip %s has no original-audio intent", clip.ID)
			}
		}
		if offsetUS > int64(^uint64(0)>>1)-windowUS {
			return fmt.Errorf("fixed-media duration overflows")
		}
		offsetUS += windowUS
	}
	if offsetUS <= 0 {
		return fmt.Errorf("fixed-media duration is empty")
	}
	if silent {
		scene.AudioIntents = []capabilityaudio.AudioIntent{{Mode: capabilityaudio.AudioSilence, TimelineDurationUS: offsetUS}}
	}
	scene.DurationUS = offsetUS
	scene.DurationMS = offsetUS / 1000
	if len(scene.AudioIntents) > 0 {
		scene.Audio = scene.AudioIntents[0]
	}
	return nil
}

func SceneUsesClipAudio(scene contract.Scene, clipID string) bool {
	for _, intent := range scene.AudioIntents {
		if intent.Mode == capabilityaudio.AudioClip && intent.ClipAssetID == clipID {
			return true
		}
	}
	return scene.Audio.Mode == capabilityaudio.AudioClip && scene.Audio.ClipAssetID == clipID
}

// sceneNeedsClipAudio follows the tracks that survive the selected mix policy.
// VOICEOVER_ONLY still carries explicitly protected original audio (for
// no_voiceover clips and stock audio); those paths must be materialized before
// canonical compilation even when the scene itself is not fixed media.
func sceneNeedsClipAudio(scene contract.Scene, clipID string, policy capabilityaudio.AudioMixPolicy) bool {
	return scriptaudio.SceneNeedsClipAudio(scene, clipID, policy)
}
