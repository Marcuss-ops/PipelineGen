package scriptgeneration

import (
	"testing"

	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestBuildGenerateRequest_ForceRefreshReachesAllGenerationCaches(t *testing.T) {
	env := &scriptpkg.GenerationEnvelopeV2{
		Version:      3,
		ForceRefresh: true,
		Items: []scriptpkg.GenerationItemV2{{
			ID:       "vidrush-cold",
			Title:    "VidRush cold certification",
			Language: "en",
			Source: scriptpkg.SourceSpec{
				Type:  scriptpkg.SourceText,
				Topic: "independent scenes",
			},
			ScriptParams: scriptpkg.ScriptSpec{
				Segments: []scriptpkg.ScriptSegment{
					{ID: "coastal-road", Topic: "coastal road", SourceText: "A drone follows a coastal highway.", TargetWords: 40},
					{ID: "latte-art", Topic: "latte art", SourceText: "A barista pours latte art.", TargetWords: 40},
					{ID: "trail-runner", Topic: "trail runner", SourceText: "A trail runner climbs a mountain ridge.", TargetWords: 40},
				},
			},
			MediaPlan: mediadomain.MediaPlanSpec{},
		}},
	}

	got, err := BuildGenerateRequest(env, "vidrush-cold-key")
	if err != nil {
		t.Fatal(err)
	}
	if !got.ForceRefresh {
		t.Fatal("envelope force_refresh must reach GenerateRequest")
	}
	if !got.Source.ForceRefresh {
		t.Fatal("envelope force_refresh must bypass source cache")
	}
	if !got.ScriptParams.ForceRefresh {
		t.Fatal("envelope force_refresh must bypass script memory cache")
	}
	if !got.MediaPlan.ForceRefreshExtraction {
		t.Fatal("envelope force_refresh must bypass VidRush extraction cache")
	}
	if !got.MediaPlan.ForceRefreshAssets {
		t.Fatal("envelope force_refresh must bypass VidRush provider/materialization cache")
	}
	if len(got.ScriptParams.Segments) != 3 {
		t.Fatalf("explicit scene topology lost while applying force_refresh: got %d segments", len(got.ScriptParams.Segments))
	}
	for i, want := range []string{"coastal-road", "latte-art", "trail-runner"} {
		if got.ScriptParams.Segments[i].ID != want {
			t.Fatalf("segment[%d] id=%q want=%q", i, got.ScriptParams.Segments[i].ID, want)
		}
	}
}

func TestBuildGenerateRequest_InvalidationScopeStaysTargeted(t *testing.T) {
	env := &scriptpkg.GenerationEnvelopeV2{
		Version:           3,
		InvalidationScope: []string{"tts"},
		Items: []scriptpkg.GenerationItemV2{{
			ID:       "vidrush-tts-only",
			Title:    "TTS scope",
			Language: "it",
			Source: scriptpkg.SourceSpec{
				Type:  scriptpkg.SourceText,
				Topic: "scope test",
			},
			ScriptParams: scriptpkg.ScriptSpec{
				Segments: []scriptpkg.ScriptSegment{
					{ID: "one", Topic: "one", SourceText: "Testo di prova per la scena uno.", TargetWords: 7},
				},
			},
			MediaPlan: mediadomain.MediaPlanSpec{},
		}},
	}
	got, err := BuildGenerateRequest(env, "vidrush-tts-only-key")
	if err != nil {
		t.Fatal(err)
	}
	if got.ForceRefresh {
		t.Fatal("invalidation_scope must not set ForceRefresh")
	}
	if !got.Invalidates("tts") {
		t.Fatalf("GenerateRequest loses invalidation_scope: %v", got.InvalidationScope)
	}
	if got.Invalidates("render") || got.Invalidates("audio_master") {
		t.Fatalf("tts scope leaked to other artifacts: %v", got.InvalidationScope)
	}
	if got.Source.ForceRefresh || got.ScriptParams.ForceRefresh || got.MediaPlan.ForceRefreshExtraction || got.MediaPlan.ForceRefreshAssets {
		t.Fatalf("targeted scope bypassed non-TTS caches: %+v", got)
	}
}

func TestBuildGenerateRequest_InvalidationScopeAssetsRefreshesOnlyAssets(t *testing.T) {
	env := &scriptpkg.GenerationEnvelopeV2{
		Version:           3,
		InvalidationScope: []string{scriptpkg.InvalidationScopeAssets},
		Items: []scriptpkg.GenerationItemV2{{
			ID:       "vidrush-assets-only",
			Title:    "Assets scope",
			Language: "it",
			Source: scriptpkg.SourceSpec{
				Type:  scriptpkg.SourceText,
				Topic: "scope test",
			},
			ScriptParams: scriptpkg.ScriptSpec{
				Segments: []scriptpkg.ScriptSegment{
					{ID: "one", Topic: "one", SourceText: "Testo di prova per la scena uno.", TargetWords: 7},
				},
			},
			MediaPlan: mediadomain.MediaPlanSpec{},
		}},
	}
	got, err := BuildGenerateRequest(env, "vidrush-assets-only-key")
	if err != nil {
		t.Fatal(err)
	}
	if got.ForceRefresh || got.Source.ForceRefresh || got.ScriptParams.ForceRefresh || got.MediaPlan.ForceRefreshExtraction {
		t.Fatalf("assets scope must not trigger the global refresh: %+v", got)
	}
	if !got.MediaPlan.ForceRefreshAssets {
		t.Fatal("assets invalidation scope must refresh only media bindings")
	}
	for _, scope := range []string{"tts", "render", "audio_master", "final_assembly"} {
		if got.Invalidates(scope) {
			t.Fatalf("assets scope leaked to %s: %v", scope, got.InvalidationScope)
		}
	}
}

// Postmortem ticket 03: every targeted scope must stay focused. Invalidating
// voiceover/tts or final_assembly must never bypass source scripts, clips or
// media assets (force_refresh would do exactly that).
func TestBuildGenerateRequest_TargetedScopesKeepNonDependentCachesWarm(t *testing.T) {
	baseItem := func() scriptpkg.GenerationItemV2 {
		return scriptpkg.GenerationItemV2{
			ID:       "vidrush-scope",
			Title:    "Scope",
			Language: "it",
			Source:   scriptpkg.SourceSpec{Type: scriptpkg.SourceText, Topic: "scope"},
			ScriptParams: scriptpkg.ScriptSpec{Segments: []scriptpkg.ScriptSegment{
				{ID: "one", Topic: "one", SourceText: "Testo di prova per la scena uno.", TargetWords: 7},
			}},
			MediaPlan: mediadomain.MediaPlanSpec{},
		}
	}
	for _, scope := range []string{"tts", "render", "audio_master", "final_assembly"} {
		t.Run(scope, func(t *testing.T) {
			env := &scriptpkg.GenerationEnvelopeV2{
				Version: 3, InvalidationScope: []string{scope},
				Items: []scriptpkg.GenerationItemV2{baseItem()},
			}
			got, err := BuildGenerateRequest(env, "vidrush-scope-"+scope)
			if err != nil {
				t.Fatal(err)
			}
			if !got.Invalidates(scope) {
				t.Fatalf("scope %s was lost: %v", scope, got.InvalidationScope)
			}
			if got.ForceRefresh || got.Source.ForceRefresh || got.ScriptParams.ForceRefresh ||
				got.MediaPlan.ForceRefreshExtraction || got.MediaPlan.ForceRefreshAssets {
				t.Fatalf("scope %s bypassed non-dependent caches: %+v", scope, got)
			}
		})
	}
}
