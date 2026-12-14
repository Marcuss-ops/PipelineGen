package workunits

import (
	"fmt"
	"strings"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// runner_scene_bindings.go — direct stock and fixed-media binding projection
// onto the durable Scene surface, plus the extraction toggles and committed
// source text the postprocessor path shares.

// stockBindingIdentity returns the identity a binding names, preferring the
// segment id (stable across intro/body normalization) over the legacy scene id.
func stockBindingIdentity(input scriptpkg.StockBindingInput) string {
	if id := strings.TrimSpace(input.SegmentID); id != "" {
		return id
	}
	return strings.TrimSpace(input.SceneID)
}

// stockBodyIndexes returns the indexes of non-fixed-media scenes. Stock binds
// body scenes only: a fixed intro/outro owns its own clips.
func stockBodyIndexes(scenes []contract.Scene) []int {
	body := make([]int, 0, len(scenes))
	for i := range scenes {
		if !scenes[i].ExecutionMode.IsFixedMedia() {
			body = append(body, i)
		}
	}
	return body
}

// resolveStockBindingTarget maps one binding to exactly one body scene.
//
// Identity beats position. When the payload ALSO declared an index, that index
// must agree with the resolved position: a stale index is a payload defect,
// and binding by identity while ignoring the contradiction would hide it.
// The 2026-12-06 v26 payload declared six epilogue bindings with index 22-27
// while the epilogues sit at body ordinals 44-49; the old index-only matcher
// silently bound all six clips to the middle of the script and left the
// epilogue with no stock at all (ticket 02).
func resolveStockBindingTarget(scenes []contract.Scene, body []int, segments []scriptpkg.ScriptSegment, input scriptpkg.StockBindingInput) (int, error) {
	identity := stockBindingIdentity(input)
	if identity != "" {
		for _, index := range body {
			if scenes[index].ID != identity {
				continue
			}
			// The declared index is the position in script_params.segments.
			// Comparing it to the body ordinal measured a second space and
			// rejected every payload whose clip + comment segments fuse into
			// one scene (ticket 01, 2026-12-13).
			position := segmentPositionForScene(segments, scenes[index])
			if input.IndexSet && position >= 0 && input.Index != position {
				return -1, fmt.Errorf("stock binding %s: index %d does not match the segment position %d (index is the position in script_params.segments)", identity, input.Index, position)
			}
			return index, nil
		}
		return -1, fmt.Errorf("stock binding %s: no non-fixed scene carries that id", identity)
	}
	if len(segments) == 0 {
		// Fixtures without script_params keep the historical body-ordinal
		// meaning; a real payload always carries the segments.
		if input.Index < 0 || input.Index >= len(body) {
			return -1, fmt.Errorf("stock binding index %d is outside the %d body scenes", input.Index, len(body))
		}
		return body[input.Index], nil
	}
	if input.Index < 0 || input.Index >= len(segments) {
		return -1, fmt.Errorf("stock binding index %d is outside the %d segments", input.Index, len(segments))
	}
	if segments[input.Index].NoVoiceover {
		return -1, fmt.Errorf("stock binding index %d points at the fixed cutaway segment %q, which owns no body scene", input.Index, segments[input.Index].ID)
	}
	for _, index := range body {
		if segmentPositionForScene(segments, scenes[index]) == input.Index {
			return index, nil
		}
	}
	// A scene built without a segment index cannot be found by position; fall
	// back to the body ordinal only when the scene has no index at all.
	for position, index := range body {
		if scenes[index].Index < 0 && position == input.Index {
			return index, nil
		}
	}
	return -1, fmt.Errorf("stock binding index %d matches no scene at that segment position", input.Index)
}

// StockBindingProjectionActive reports whether the request carries a stock
// projection at all. Overlay-only runs must not acquire or bind scene video:
// stock folders are base-video input, not overlay input. One definition keeps
// the batch, streaming and validation paths from drifting apart.
func StockBindingProjectionActive(req contract.GenerateRequest) bool {
	return !req.Render.OverlaysOnly && req.MediaMode != scriptpkg.MediaModeClipOnly && len(req.StockBindings) > 0
}

// ApplyDurableStockBindings projects direct stock bindings onto the durable
// Scene surface. The legacy postprocessor path performs the equivalent
// projection on SpecScene; script.generate single-item jobs use this runner
// directly and must retain the same mixed-media contract.
//
// The projection is total and bijective: every declared binding resolves to
// exactly one body scene, and no two bindings share a scene. A binding that
// resolves nowhere is an error, never a silent skip.
func ApplyDurableStockBindings(req contract.GenerateRequest, scenes []contract.Scene) error {
	if !StockBindingProjectionActive(req) {
		return nil
	}
	body := stockBodyIndexes(scenes)
	bound := make(map[int]int, len(req.StockBindings))
	for i, input := range req.StockBindings {
		target, err := resolveStockBindingTarget(scenes, body, req.ScriptParams.Segments, input)
		if err != nil {
			return err
		}
		if prior, duplicate := bound[target]; duplicate {
			return fmt.Errorf("stock binding %d and %d both target scene %q", prior, i, scenes[target].ID)
		}
		bound[target] = i
		scenes[target].Stock = stockBindingFromInput(input)
		// Stock-only scenes do not receive a clip duration. The narration is
		// still the scene's timeline: a 4s stock window under 34s of verbatim
		// speech must not truncate the epilogue (2026-12-06 validation run).
		// Only a scene with no derivable speech falls back to the stock window.
		if scenes[target].DurationMS <= 0 {
			if narrationMS := stockSceneNarrationMS(req, scenes[target]); narrationMS > 0 {
				scenes[target].DurationMS = narrationMS
				scenes[target].DurationUS = narrationMS * 1000
			} else if scenes[target].Stock.DurationMs > 0 {
				scenes[target].DurationMS = scenes[target].Stock.DurationMs
				scenes[target].DurationUS = scenes[target].Stock.DurationMs * 1000
			}
		}
	}
	if len(bound) != len(req.StockBindings) {
		return fmt.Errorf("stock binding projection covered %d of %d declared bindings", len(bound), len(req.StockBindings))
	}
	return nil
}

// ValidateStockBindingsApplied proves the projection is complete after a
// streaming run assembled its scenes: every declared binding still resolves,
// the target scene carries Stock, and no two bindings share a target.
func ValidateStockBindingsApplied(req contract.GenerateRequest, scenes []contract.Scene) error {
	if !StockBindingProjectionActive(req) {
		return nil
	}
	body := stockBodyIndexes(scenes)
	seen := make(map[int]int, len(req.StockBindings))
	for i, input := range req.StockBindings {
		target, err := resolveStockBindingTarget(scenes, body, req.ScriptParams.Segments, input)
		if err != nil {
			return err
		}
		if prior, duplicate := seen[target]; duplicate {
			return fmt.Errorf("stock binding %d and %d both target scene %q", prior, i, scenes[target].ID)
		}
		seen[target] = i
		if scenes[target].Stock == nil {
			return fmt.Errorf("stock binding %s resolved to scene %q but the scene carries no stock binding", stockBindingIdentity(input), scenes[target].ID)
		}
	}
	return nil
}

// stockSceneNarrationMS returns the deterministic speech span of a verbatim
// scene, or 0 when the run is generated (no final narration is available yet)
// or the scene carries no text. It is the one derivation both stock projection
// paths use, so a stock window can never truncate narration.
func stockSceneNarrationMS(req contract.GenerateRequest, scene contract.Scene) int64 {
	if !req.ScriptParams.SourceTextVerbatim {
		return 0
	}
	text := strings.TrimSpace(scene.Text[req.SourceLanguage])
	if text == "" {
		for _, candidate := range scene.Text {
			if text = strings.TrimSpace(candidate); text != "" {
				break
			}
		}
	}
	return scriptpkg.EstimateSpeechDurationMS(text, 0)
}

// stockBindingFromInput is the single projection from the caller's binding
// input onto the durable scene binding. Both the batch preflight and the
// streaming per-scene path use it, so the two cannot diverge.
func stockBindingFromInput(input scriptpkg.StockBindingInput) *scriptpkg.StockBinding {
	return &scriptpkg.StockBinding{
		AssetID: input.AssetID, Name: input.Name, Source: input.Source,
		DriveLink: input.DriveLink, FolderID: input.FolderID,
		FolderLink: input.FolderLink, Score: input.Score, Fallback: input.Fallback,
		PoolSlot: input.IsPool(),
		StartMs:  input.StartMs, EndMs: input.EndMs, DurationMs: input.EndMs - input.StartMs,
	}
}

// ApplyDurableStockBindingToScene is the streaming counterpart of
// ApplyDurableStockBindings. ORCH-07: the SceneTextReady coordinator is
// submitted one scene at a time, so projecting stock only after the stream
// joins would let the coordinator observe `Stock == nil` and launch Chronon
// renders the final assembler must then discard. Binding the scene BEFORE it
// is committed makes `scene.Stock != nil` an invariant from birth.
//
// bodyOrdinal is the zero-based position of this scene among non-fixed-media
// body scenes, matching the index space ApplyDurableStockBindings uses.
func ApplyDurableStockBindingToScene(req contract.GenerateRequest, scene *contract.Scene, bodyOrdinal int) error {
	if scene == nil || scene.ExecutionMode.IsFixedMedia() || !StockBindingProjectionActive(req) {
		return nil
	}
	// The declared index is a segment position. A scene that names a segment
	// resolves by ID first, because the fixed-section injection renumbers
	// Scene.Index; bodyOrdinal is the fallback for a request without segments.
	position := bodyOrdinal
	if len(req.ScriptParams.Segments) > 0 {
		if fromSegments := segmentPositionForScene(req.ScriptParams.Segments, *scene); fromSegments >= 0 {
			position = fromSegments
		}
	}
	for _, input := range req.StockBindings {
		identity := stockBindingIdentity(input)
		if identity != "" {
			if identity != strings.TrimSpace(scene.ID) {
				continue
			}
			if input.IndexSet && input.Index != position {
				return fmt.Errorf("stock binding %s: index %d does not match the segment position %d (index is the position in script_params.segments)", identity, input.Index, position)
			}
		} else if input.Index != position {
			continue
		}
		scene.Stock = stockBindingFromInput(input)
		// Stock-only scenes do not receive a clip duration. As in the batch
		// projection, verbatim narration owns the scene length; the stock
		// window is only the per-placement source.
		if scene.DurationMS <= 0 {
			if narrationMS := stockSceneNarrationMS(req, *scene); narrationMS > 0 {
				scene.DurationMS = narrationMS
				scene.DurationUS = narrationMS * 1000
			} else if scene.Stock.DurationMs > 0 {
				scene.DurationMS = scene.Stock.DurationMs
				scene.DurationUS = scene.Stock.DurationMs * 1000
			}
		}
		return nil
	}
	return nil
}

// segmentPositionForScene resolves the position in script_params.segments that
// a scene was born from: the segment ID first (stable across renumbering),
// then the scene index when it still points inside the segment list.
func segmentPositionForScene(segments []scriptpkg.ScriptSegment, scene contract.Scene) int {
	if id := strings.TrimSpace(scene.ID); id != "" {
		for i := range segments {
			if strings.TrimSpace(segments[i].ID) == id {
				return i
			}
		}
	}
	if scene.Index >= 0 && (len(segments) == 0 || scene.Index < len(segments)) {
		return scene.Index
	}
	return -1
}

// StreamingBodyOrdinal derives a streamed scene's zero-based position among
// non-fixed-media body scenes from the immutable request segments. Streaming
// generation completes out of order, so an arrival counter hands the second
// completed scene position 0 and every positional stock binding either binds
// the wrong scene or fails the declared-index check. This is the
// order-independent counterpart of stockBodyIndexes: a no_voiceover segment
// becomes fixed media and owns no body position, exactly as the joined batch
// projection excludes it.
//
// The false result means the request cannot prove the scene's position (no
// segment matches its id or index, or its segment is a fixed cutaway). Callers
// must fail closed instead of guessing from completion order.
func StreamingBodyOrdinal(req contract.GenerateRequest, scene contract.Scene) (int, bool) {
	segments := req.ScriptParams.Segments
	if len(segments) == 0 {
		return 0, false
	}
	segmentIndex := -1
	if id := strings.TrimSpace(scene.ID); id != "" {
		for i := range segments {
			if strings.TrimSpace(segments[i].ID) == id {
				segmentIndex = i
				break
			}
		}
	}
	if segmentIndex < 0 && scene.Index >= 0 && scene.Index < len(segments) {
		segmentIndex = scene.Index
	}
	if segmentIndex < 0 || segments[segmentIndex].NoVoiceover {
		return 0, false
	}
	ordinal := 0
	for i := 0; i < segmentIndex; i++ {
		if !segments[i].NoVoiceover {
			ordinal++
		}
	}
	return ordinal, true
}

// fixedMediaClipProjection creates the authoritative clip/audio projection
// for a protected section. A partial playback window applies to each bound
// clip; the zero-value policy has already normalized to the canonical default
// window before this projection is built.
func FixedMediaClipProjection(ids []string, playback scriptpkg.FixedPlaybackPolicy) ([]*contract.ClipReference, []capabilityaudio.AudioIntent, int64) {
	playback = playback.Normalize()
	clips := make([]*contract.ClipReference, 0, len(ids))
	intents := make([]capabilityaudio.AudioIntent, 0, len(ids))
	var durationUS int64
	for i, id := range ids {
		clip := &contract.ClipReference{ID: id}
		windowUS := fixedPlaybackDurationUS(playback)
		intent := capabilityaudio.AudioIntent{
			Mode:                   capabilityaudio.AudioClip,
			ClipAssetID:            id,
			SourceInUS:             playback.SourceInMS * 1000,
			SourceDurationUS:       windowUS,
			TimelineOffsetUS:       durationUS,
			UseOriginalAudio:       playback.AudioMode == scriptpkg.FixedPlaybackOriginalClip,
			ProtectedOriginalAudio: playback.AudioMode == scriptpkg.FixedPlaybackOriginalClip,
		}
		if playback.AudioMode == scriptpkg.FixedPlaybackSilence {
			intent = capabilityaudio.AudioIntent{Mode: capabilityaudio.AudioSilence, TimelineOffsetUS: durationUS, TimelineDurationUS: windowUS}
		}
		if windowUS > 0 {
			intent.TimelineDurationUS = windowUS
			durationUS += windowUS
		}
		clip.SourceInMS = playback.SourceInMS
		clip.SourceOutMS = playback.SourceOutMS
		if i == 0 && playback.AudioMode == scriptpkg.FixedPlaybackOriginalClip {
			clip.AudioAssetID = id
		}
		clips = append(clips, clip)
		intents = append(intents, intent)
	}
	return clips, intents, durationUS
}

// CommittedSegmentSourceText resolves the immutable evidence belonging to a
// committed scene. It intentionally never falls back to the generated
// narration: a missing segment brief remains visible to the enricher as
// missing evidence instead of silently broadening to the global source.
func SceneExtractionToggle(req contract.GenerateRequest, scene contract.Scene) scriptpkg.Toggle {
	segmentToggle := scriptpkg.ToggleDefault
	matchedByID := false
	for _, segment := range req.ScriptParams.Segments {
		if id := strings.TrimSpace(segment.ID); id != "" && id == strings.TrimSpace(scene.ID) {
			segmentToggle = segment.ExtractEntities
			matchedByID = true
			break
		}
	}
	if !matchedByID && scene.Index >= 0 && scene.Index < len(req.ScriptParams.Segments) {
		segment := req.ScriptParams.Segments[scene.Index]
		segmentID := strings.TrimSpace(segment.ID)
		if segmentID == "" || segmentID == strings.TrimSpace(scene.ID) {
			segmentToggle = segment.ExtractEntities
		}
	}
	if segmentToggle == "" || segmentToggle == scriptpkg.ToggleDefault {
		return req.ExtractEntities
	}
	return segmentToggle
}

func CommittedSegmentSourceText(req contract.GenerateRequest, scene contract.Scene) string {
	for _, segment := range req.ScriptParams.Segments {
		if strings.TrimSpace(segment.ID) != "" && strings.TrimSpace(segment.ID) == strings.TrimSpace(scene.ID) && strings.TrimSpace(segment.SourceText) != "" {
			return strings.TrimSpace(segment.SourceText)
		}
	}
	if scene.Index >= 0 && scene.Index < len(req.ScriptParams.Segments) {
		segment := req.ScriptParams.Segments[scene.Index]
		if segmentID := strings.TrimSpace(segment.ID); segmentID == "" || segmentID == strings.TrimSpace(scene.ID) {
			if source := strings.TrimSpace(segment.SourceText); source != "" {
				return source
			}
		}
	}
	return ""
}

// generateSceneTextStreaming drives the streaming SceneTextStreamer, firing
// one SceneCommitted (SceneTextReady) per scene as it is emitted and
