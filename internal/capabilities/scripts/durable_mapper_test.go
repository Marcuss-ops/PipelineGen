package scriptgeneration

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	job "github.com/Marcuss-ops/PipelineGen/internal/kernel/job"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestDurableResultToDomainPreservesOutputTextAndWordCount(t *testing.T) {
	in := &GenerateResult{
		Output:    GenerateOutput{Text: "La civiltà Maya prosperò.", WordCount: 4},
		WordCount: 99,
	}

	out := DurableResultToDomain(in)
	require.NotNil(t, out)
	assert.Equal(t, "La civiltà Maya prosperò.", out.Output.Text)
	assert.Equal(t, 4, out.Output.WordCount)
}

// TestDurableResultToDomainCarriesRenderStageProgress pins the wire between the
// durable lane's render fan-out and the parent-visible result: the domain
// envelope has no LocalizedRenders field, so without this projection the render
// stage would stop at the capability boundary and no parent could observe it.
func TestDurableResultToDomainCarriesRenderStageProgress(t *testing.T) {
	in := &GenerateResult{}
	recordRenderStageProgress(in, LocalizedRenderResult{SceneID: "scene-1", Language: "it", ClipID: "clip-7", Status: "RENDERED"})

	out := DurableResultToDomain(in)
	require.NotNil(t, out)
	progress, ok := out.StageProgress[string(job.StageRender)]
	require.True(t, ok, "render stage must reach the domain result")
	require.Len(t, progress.Languages, 1)
	assert.Equal(t, job.StageRender, progress.Languages[0].Stage)
	assert.Equal(t, "it", progress.Languages[0].Language)
	assert.Equal(t, "render-v2/scene-1/it/clip-7/placement/0/in-us/0/out-us/0", progress.Languages[0].Unit)
	assert.Equal(t, job.StageCompleted, progress.Languages[0].Status)
	assert.Equal(t, 1, progress.Completed)
	assert.Equal(t, 1, progress.Total)
}

func TestDurableResultToDomainMapsMixedStockAlongsideClip(t *testing.T) {
	in := &GenerateResult{Scenes: []Scene{{
		ID: "scene-0", Index: 0, Text: map[Language]string{"en": "Mixed scene."},
		Clip:  &ClipReference{ID: "clip-0", DriveLink: "https://drive.google.com/file/d/clip/view"},
		Stock: &scriptpkg.StockBinding{FolderID: "folder-1", FolderLink: "https://drive.google.com/drive/folders/folder-1", EndMs: 5000, DurationMs: 5000},
	}}}
	out := DurableResultToDomain(in)
	require.NotNil(t, out)
	require.Len(t, out.Output.SpecScene.Scenes, 1)
	scene := out.Output.SpecScene.Scenes[0]
	assert.NotNil(t, scene.Bindings.Clip)
	assert.Equal(t, "clip-0", scene.Bindings.Clip.ClipID)
	require.NotNil(t, scene.Bindings.Stock)
	assert.Equal(t, "folder-1", scene.Bindings.Stock.FolderID)
}

// TestDurableResultToDomainMapsFixedSectionsFromRoleNotID certifies that
// fixed intro/outro sections reach the durable domain surface with their
// document kinds derived from the explicit SceneRole — never from the scene
// ID. A custom-ID fixed scene (e.g. "branded-intro") must still map to the
// intro document section, and its DisplayText must never leak into the
// generated Text surface.
func TestDurableResultToDomainMapsFixedSectionsFromRoleNotID(t *testing.T) {
	in := &GenerateResult{Scenes: []Scene{
		{
			ID: "branded-intro", Index: 0,
			Role:          scriptpkg.SceneRoleOpening,
			ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
			Text:          map[Language]string{"en": "Welcome"},
			Clips:         []*ClipReference{{ID: "intro-clip-a"}},
		},
		{
			ID: "body-1", Index: 1,
			Text: map[Language]string{"en": "Body copy"},
			Clip: &ClipReference{ID: "body-clip"},
		},
		{
			ID: "branded-outro", Index: 2,
			Role:          scriptpkg.SceneRoleClosing,
			ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
			Text:          map[Language]string{"en": "Thanks"},
			Clips:         []*ClipReference{{ID: "outro-clip-a"}},
		},
	}}
	out := DurableResultToDomain(in)
	require.NotNil(t, out)
	scenes := out.Output.SpecScene.Scenes
	require.Len(t, scenes, 3)
	intro := scenes[0]
	if intro.Kind != scriptpkg.SceneIntro || intro.ID != "branded-intro" {
		t.Fatalf("fixed intro = kind %q id %q, want SceneIntro on custom id", intro.Kind, intro.ID)
	}
	if intro.Text != "" || intro.DisplayText != "Welcome" {
		t.Fatalf("fixed intro text=%q display=%q, want empty narration + display text", intro.Text, intro.DisplayText)
	}
	if !intro.ExecutionMode.IsFixedMedia() {
		t.Fatalf("fixed intro execution mode = %q", intro.ExecutionMode)
	}
	if scenes[1].Kind != scriptpkg.SceneClip {
		t.Fatalf("body kind = %q, want SceneClip", scenes[1].Kind)
	}
	outro := scenes[2]
	if outro.Kind != scriptpkg.SceneOutro || outro.ID != "branded-outro" {
		t.Fatalf("fixed outro = kind %q id %q, want SceneOutro on custom id", outro.Kind, outro.ID)
	}
}

// TestDurableResultToDomainMapsEntitiesIntoArtifacts certifies the durable
// entity surfacing fix end-to-end: the entity aggregate carried on the durable
// GenerateResult must reach the domain Artifacts.Entities block so the
// persisted domain surface and the wire result agree on the same typed
// persons/places/concepts projection.
func TestDurableResultToDomainMapsEntitiesIntoArtifacts(t *testing.T) {
	in := &GenerateResult{
		Entities: &scriptpkg.EntityResult{
			Persons:  []scriptpkg.Entity{{Value: "Jackie Chan", Type: "PERSON"}},
			Places:   []scriptpkg.Entity{{Value: "Hong Kong", Type: "LOCATION"}},
			Concepts: []scriptpkg.Entity{{Value: "martial arts", Type: "CONCEPT"}},
		},
	}
	out := DurableResultToDomain(in)
	require.NotNil(t, out)
	require.NotNil(t, out.Artifacts.Entities, "durable entities must be mapped into Artifacts.Entities")
	assert.Equal(t, "Jackie Chan", out.Artifacts.Entities.Persons[0].Value)
	assert.Equal(t, "Hong Kong", out.Artifacts.Entities.Places[0].Value)
	assert.Equal(t, "martial arts", out.Artifacts.Entities.Concepts[0].Value)
}

// TestDurableResultToDomainMapsTimingBundle certifies the published timing
// bundle (timing.json SSOT + optional SRT/VTT links + hashes) reaches the
// legacy domain VoiceoverBinding.Timing surface so the persisted domain
// envelope exposes the same timing references as the durable capability
// result.
func TestDurableResultToDomainMapsTimingBundle(t *testing.T) {
	in := &GenerateResult{
		Scenes: []Scene{{
			ID:    "scene-0",
			Index: 0,
			Text:  map[Language]string{"en": "Hello world."},
			Voiceover: map[Language]AudioReference{
				"en": {
					URL:      "https://drive.google.com/file/d/voice-en/view",
					FilePath: "/tmp/voice-en.mp3",
					Duration: 1.0,
					TimingBundle: &scriptpkg.VoiceoverTimingBinding{
						Status:       "completed",
						JSONLink:     "https://drive.google.com/file/d/timing-en-json/view",
						SRTLink:      "https://drive.google.com/file/d/timing-en-srt/view",
						VTTLink:      "https://drive.google.com/file/d/timing-en-vtt/view",
						BoundaryMode: "word",
						WordCount:    2,
						TextSHA256:   "text-hash",
						AudioSHA256:  "audio-hash",
					},
				},
			},
		}},
	}

	out := DurableResultToDomain(in)
	require.NotNil(t, out)
	require.Len(t, out.Output.SpecScene.Scenes, 1)
	binding := out.Output.SpecScene.Scenes[0].Bindings.Voiceover
	require.NotNil(t, binding, "voiceover binding must be mapped")
	require.Contains(t, binding.Timing, "en", "timing bundle must be mapped per language")
	timing := binding.Timing["en"]
	assert.Equal(t, "completed", timing.Status)
	assert.Equal(t, "https://drive.google.com/file/d/timing-en-json/view", timing.JSONLink)
	assert.Equal(t, "https://drive.google.com/file/d/timing-en-srt/view", timing.SRTLink)
	assert.Equal(t, "https://drive.google.com/file/d/timing-en-vtt/view", timing.VTTLink)
	assert.Equal(t, "word", timing.BoundaryMode)
	assert.Equal(t, 2, timing.WordCount)
	assert.Equal(t, "text-hash", timing.TextSHA256)
	assert.Equal(t, "audio-hash", timing.AudioSHA256)
}

// TestDurableResultToDomainPreservesFinalAudioContainerAndDurationUS
// certifies the persisted final_audio block carries the two certified
// certification fields (container + duration_us) alongside the existing
// codec/profile/hash surface, so the technical JSON emitted to consumers is
// the same block the document renders — never a re-derived copy.
func TestDurableResultToDomainPreservesFinalAudioContainerAndDurationUS(t *testing.T) {
	in := &GenerateResult{AudioOutput: AudioOutput{FinalAudio: &FinalAudioReference{
		AssetID:       "final-audio-it",
		Path:          "/tmp/final_audio_it.m4a",
		Container:     "m4a",
		Codec:         "aac",
		Profile:       "LC",
		SampleRate:    48000,
		Channels:      2,
		ChannelLayout: "stereo",
		DurationUS:    45_000_000,
		DurationMS:    45_000,
		FinalMix:      true,
		CopyEligible:  true,
	}},
	}

	out := DurableResultToDomain(in)
	if out == nil || out.FinalAudio == nil {
		t.Fatal("final audio was not mapped to the domain result")
	}
	if out.FinalAudio.Container != "m4a" || out.FinalAudio.DurationUS != 45_000_000 {
		t.Fatalf("container/duration_us not preserved: %+v", out.FinalAudio)
	}

	encoded, err := json.Marshal(out.FinalAudio)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]any
	if err := json.Unmarshal(encoded, &wire); err != nil {
		t.Fatal(err)
	}
	if wire["container"] != "m4a" {
		t.Fatalf("container missing from persisted final_audio JSON: %s", encoded)
	}
	if wire["duration_us"] != float64(45_000_000) {
		t.Fatalf("duration_us missing from persisted final_audio JSON: %s", encoded)
	}
}

// TestDurableResultToDomainCarriesExtractiveEditorialProducts certifies the
// summary/bullets/heavy-sentence data products reach the persisted domain
// payload. Without this projection the extractive analysis would compute on
// the capability side and be dropped before the video result is written.
func TestDurableResultToDomainCarriesExtractiveEditorialProducts(t *testing.T) {
	in := &GenerateResult{
		Summary:      "La civiltà Maya prosperò nelle città-stato.",
		BulletPoints: []string{"Città-stato indipendenti", "Agricoltura intensiva"},
		ChapterManifest: &scriptpkg.ChapterManifest{SchemaVersion: "chapter_manifest.v1", Chapters: []scriptpkg.ChapterManifestEntry{{
			Title: "Città-stato Maya", TitleSource: "extractive_keyphrase", StartSentence: 0, EndSentence: 2,
			Bullets: []scriptpkg.ChapterBullet{{StartSentence: 0, EndSentence: 2, Text: "La civiltà Maya prosperò. La civiltà Maya organizzò città-stato."}},
		}}},
		HeavySentences: []scriptpkg.ImportantSentence{
			{Index: 1, Text: "La civiltà Maya prosperò.", Importance: 0.91},
		},
	}

	out := DurableResultToDomain(in)
	require.NotNil(t, out)
	assert.Equal(t, "La civiltà Maya prosperò nelle città-stato.", out.Summary)
	assert.Equal(t, []string{"Città-stato indipendenti", "Agricoltura intensiva"}, out.BulletPoints)
	require.Len(t, out.HeavySentences, 1)
	assert.Equal(t, "La civiltà Maya prosperò.", out.HeavySentences[0].Text)
	require.NotNil(t, out.ChapterManifest)
	assert.Equal(t, "chapter_manifest.v1", out.ChapterManifest.SchemaVersion)
	require.Len(t, out.ChapterManifest.Chapters, 1)
	assert.Equal(t, 2, out.ChapterManifest.Chapters[0].EndSentence)

	encoded, err := json.Marshal(out)
	require.NoError(t, err)
	var wire map[string]any
	require.NoError(t, json.Unmarshal(encoded, &wire))
	assert.Equal(t, "La civiltà Maya prosperò nelle città-stato.", wire["summary"],
		"summary must survive the durable JSON projection consumed by the video payload")
	assert.NotNil(t, wire["bullet_points"])
	assert.NotNil(t, wire["heavy_sentences"])
	assert.Equal(t, "chapter_manifest.v1", wire["chapter_manifest"].(map[string]any)["schema_version"])
}
