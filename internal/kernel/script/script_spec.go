package script

import "strings"

// ScriptSegment is the canonical per-block payload entry
// (PR-CS-1, July 2026). Each script is decomposed into an ordered
// list of segments with optional per-segment source_text. DoD-driven
// contract (godlike/06 SSOT):
//   - Topic is required at runtime (validator enforces non-empty).
//   - source_text present → rewrite / improve that text only.
//   - source_text absent → write the segment from Topic + global source.
//   - target_words > 0 → use it; else fall back to
//     ScriptSpec.SegmentWords, else to ScriptSpec.TargetWords,
//     else default 80.
//
// ScriptSpec.Segments is the SOLE canonical owner;
// SourceSpec and Item layers consume via generator-normalizer copies.
type ScriptSegment struct {
	ID   string `json:"id,omitempty"`
	Kind string `json:"kind,omitempty"`
	// DurationMS is an explicit editorial scene duration. It lets verbatim,
	// no-voiceover runs build a timeline without synthesizing audio.
	DurationMS int64 `json:"duration_ms,omitempty"`
	// NoVoiceover marks this segment as an editorial clip cutaway: the bound
	// clip is shown with its original audio, no TTS is synthesized, and the
	// clip is rendered through the localized lane when clip styling is enabled.
	// An omitted DurationMS uses the canonical runtime asset duration.
	NoVoiceover bool `json:"no_voiceover,omitempty"`
	// AudioMode selects the audio of a NoVoiceover cutaway. Omitted means
	// original_clip, which keeps the clip's own audio in the mix. "silence"
	// keeps the footage as video only, so a run that must deliver ONE speaker
	// (the generated narration) never mixes the source voices under it.
	AudioMode FixedPlaybackAudioMode `json:"audio_mode,omitempty"`
	// ClipAudioGainDB sets the level of a cutaway's original audio in the
	// delivered master (0 dB means unity). It lets a narrated documentary keep
	// the source speakers audible UNDER the narration instead of at the same
	// level, which reads as a second voiceover. Omitted keeps unity.
	ClipAudioGainDB *float64 `json:"clip_audio_gain_db,omitempty"`
	// ShortPhraseOverlay explicitly requests one static short-phrase overlay
	// for this verbatim segment, using its editorial duration as the display window.
	ShortPhraseOverlay bool `json:"short_phrase_overlay,omitempty"`
	// ExtractEntities overrides the run-level extraction toggle for this
	// scene. default/omitted inherits output.extract_entities.
	ExtractEntities Toggle `json:"extract_entities,omitempty"`
	// OverlayCategories overrides visual category enablement for this scene.
	// default/omitted inherits the GenerationItemV2 setting.
	OverlayCategories map[OverlayCategory]Toggle `json:"overlay_categories,omitempty"`
	Topic             string                     `json:"topic"`
	// Act/PrevAct/NextAct carry the editorial arc into the generation prompt
	// (QS-03, 2026-12-26). They are optional: payloads without an arc keep
	// their historical behaviour.
	Act        string   `json:"act,omitempty"`
	PrevAct    string   `json:"prev_act,omitempty"`
	NextAct    string   `json:"next_act,omitempty"`
	SourceText string   `json:"source_text,omitempty"`
	ClipIDs    []string `json:"clip_ids,omitempty"`
	// StockClipIDs marks, per clip, the clip_ids owned by this segment that
	// are used AS STOCK: the clip's original audio joins the generated
	// voiceover mix at full original volume, while its video is never
	// rendered (no clip.render) and never shown in the final video. The
	// scene itself is stock-visual: a bound stock folder provides its video
	// and no localized clip render is produced for the marked clips. Every
	// entry must be one of the segment's clip_ids.
	StockClipIDs []string `json:"stock_clip_ids,omitempty"`
	// StockFolderID/StockFolderLink select a Drive folder whose stock assets
	// belong to this segment. The ingress expands these fields into the
	// internal stock binding contract; callers do not need to provide
	// stock_bindings manually.
	StockFolderID   string `json:"stock_folder_id,omitempty"`
	StockFolderLink string `json:"stock_folder_link,omitempty"`
	TargetWords     int    `json:"target_words,omitempty"`
	// MinWords and MaxWords are optional hard QA bounds. An explicit bound is
	// exact: only a bare TargetWords is relaxed by the canonical tolerance.
	// MaxWords is never inferred from TargetWords.
	MinWords int `json:"min_words,omitempty"`
	MaxWords int `json:"max_words,omitempty"`
	// RequiredFacts are literal anchors the accepted narration must contain
	// (a date such as "17 dicembre", a reported attribution, a hearing date).
	// Prompt instructions alone do not enforce presence: the generator
	// regenerates and the runner refuses the draft before TTS when an anchor
	// is missing, so a short factual beat cannot be silently dropped.
	RequiredFacts []string `json:"required_facts,omitempty"`
	// RequiredAnchors is the published payload spelling of RequiredFacts
	// (Ticket 06, 2026-12-03: `required_anchors: ["17 dicembre"]`). The
	// strict decoder rejects a key no field reads, so accepting both names
	// is what keeps the documented payload decodable; Anchors() folds them
	// into the one list every gate consumes rather than leaving a second
	// field the validators ignore.
	RequiredAnchors []string `json:"required_anchors,omitempty"`
}

// Anchors returns the segment's required factual anchors from BOTH accepted
// spellings. It is the single reader the resolvers, the prompt builder, the
// generator and the pre-TTS gate must use: reading only RequiredFacts would
// accept a payload that declared required_anchors and then enforce nothing.
// Duplicates are dropped case-insensitively, so declaring the same date twice
// does not report it twice; order follows the declaration.
func (s ScriptSegment) Anchors() []string {
	if len(s.RequiredAnchors) == 0 && len(s.RequiredFacts) == 0 {
		return nil
	}
	out := make([]string, 0, len(s.RequiredAnchors)+len(s.RequiredFacts))
	seen := make(map[string]struct{}, cap(out))
	for _, group := range [][]string{s.RequiredAnchors, s.RequiredFacts} {
		for _, anchor := range group {
			key := strings.ToLower(strings.TrimSpace(anchor))
			if key == "" {
				continue
			}
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, anchor)
		}
	}
	return out
}

// ScriptSpec controls the generation behaviour: sizing, style, and
// prompt versioning. TargetWords and MinWords apply exclusively to the
// generated BODY. Protected fixed-media sections (including DisplayText)
// are timeline/document content and are never included in either budget.
// Identity fields (Language, Tone, Model) live
// on GenerationItemV2; the normalizer merges them into the resolved
// plan.
//
// PR-CS-1 (July 2026): Segments is the per-block payload.
// Each segment MUST have a non-empty Topic (validator enforces).
// The engine prompt renders one block per segment in order.
type ScriptSpec struct {
	TargetWords int `json:"target_words,omitempty"`
	Concurrency int `json:"concurrency,omitempty"`
	// VoiceoverGroup is populated internally from output.voiceover_group.
	// The nested payload spelling is retained as a decode tombstone and is
	// rejected by the canonical-owner gate.
	VoiceoverGroup string `json:"voiceover_group,omitempty"`
	// SingleScene requests one consolidated SpecScene in the generated
	// output. It is useful for short single-segment documents where the
	// narrative must remain one continuous scene.
	SingleScene bool `json:"single_scene,omitempty"`
	Duration    int  `json:"duration,omitempty"`
	MinWords    int  `json:"min_words,omitempty"`
	// MinTotalWords and MaxTotalWords optionally bound the SUM of every
	// segment's words. Per-segment bounds cannot express an epilogue that is
	// 500-800 words across six blocks: six maxima of 130 allow 780, yet six
	// generated blocks of 300 each (the 2026-12-06 1,787-word epilogue) satisfy
	// every block bound. An explicit total is a hard contract, not a tolerance.
	MinTotalWords int `json:"min_total_words,omitempty"`
	MaxTotalWords int `json:"max_total_words,omitempty"`
	// MinDurationMS/MaxDurationMS declare the acceptable FINAL duration of the
	// piece. Preflight compares them with the speech estimate (words / rate)
	// plus fixed media windows; the render records the probed duration. Five
	// 2026-12-06 videos were planned at 38-47 minutes and delivered 25-30 with
	// no automated check on either side.
	MinDurationMS int64           `json:"min_duration_ms,omitempty"`
	MaxDurationMS int64           `json:"max_duration_ms,omitempty"`
	SegmentWords  int             `json:"segment_words,omitempty"`
	Segments      []ScriptSegment `json:"segments,omitempty"`
	// SourceTextVerbatim makes per-segment SourceText the exact narration
	// input for translate-only runs; the script text generator is bypassed.
	SourceTextVerbatim bool `json:"source_text_verbatim,omitempty"`
	// AutoBeats lets a segment above the small-model comfort ceiling (220
	// words) be generated as consecutive beats instead of being refused:
	// PlanBeats splits the target, each beat is one model call, and the beat
	// texts are concatenated into the single scene the segment owns. It only
	// affects generated text (never source_text_verbatim or clip-evidence
	// plans), and a beat failure fails the segment — a truncated narration is
	// never delivered (ticket 07).
	AutoBeats         bool     `json:"auto_beats,omitempty"`
	SegmentTopics     []string `json:"segment_topics,omitempty"`
	SentencesPerImage int      `json:"sentences_per_image,omitempty"`
	ImagesPerScene    int      `json:"images_per_scene,omitempty"`
	// MinImagesPerSource is the minimum number of ready images each image
	// provider (internet_images, image_generation) must deliver for a segment
	// before the materializer stops early. 0 disables the floor.
	MinImagesPerSource int `json:"min_images_per_source,omitempty"`
	// MediaDensity is a readable preset for visual cadence. Explicit
	// sentences_per_image/images_per_scene values always take precedence.
	MediaDensity        string `json:"media_density,omitempty"`
	Style               string `json:"style,omitempty"`
	Guidelines          string `json:"guidelines,omitempty"`
	TranscriptPolicy    string `json:"transcript_policy,omitempty"`
	OrderingStrategy    string `json:"ordering_strategy,omitempty"`
	PromptVersion       string `json:"prompt_version,omitempty"`
	EditorPromptVersion string `json:"editor_prompt_version,omitempty"`
	QAPromptVersion     string `json:"qa_prompt_version,omitempty"`
	// PlannerVersion is the scene-planning algorithm version. It is
	// part of the generation fingerprint so changes to the planner
	// invalidate cached results.
	PlannerVersion string `json:"planner_version,omitempty"`
	// ForceRefresh is populated internally from the envelope-level field. The
	// nested payload spelling is retained as a decode tombstone and rejected.
	ForceRefresh bool `json:"force_refresh,omitempty"`
	UseMemory    bool `json:"use_memory,omitempty"`
	// SkipQualityGate keeps the editorial quality metrics but prevents a
	// request-scoped gate failure from blocking persistence. It is
	// intentionally opt-in and never changes the default gate behavior.
	SkipQualityGate bool `json:"skip_quality_gate,omitempty"`
}
