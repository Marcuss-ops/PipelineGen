// Package scriptgeneration — phrase_scenario_v2_fixture_test.go makes the two
// named PHRASEMOT-10 scenarios repository-reproducible.
//
// The original audit used two live script jobs (a Rick Ross documentary and an
// economy explainer) that are not checked in and cannot be replayed without the
// live services. These fixtures keep the same scenario grammar — a multi-scene
// phrase-heavy script with short (1–5) and long (6+) copy — and run it through
// the real projection and the real BrainRust compiler. The Economy copy is the
// one already certified in e2e_cert/T03; the Rick Ross copy uses the subject and
// facts already pinned by the chart contract tests. The resulting sealed plans
// are also lowered by RenderingGen in
// internal/overlay/phrase_scenario_corpus_test.go.
package scriptgeneration

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

const phraseScenarioWordDurationUS int64 = 450_000

type phraseScenarioFixture struct {
	name      string
	language  Language
	phrases   []string
	planID    string
	videoID   string
	projectID string
}

// phraseScenarioV2Fixtures is deliberately separate from mapPlanV2Fixtures:
// the map fixture list is also consumed by map-specific assertions, while these
// two scenarios only certify the phrase lane. The golden generator and the
// real-compiler parity gate consume both lists through overlayPlanV2Fixtures.
func phraseScenarioV2Fixtures(t *testing.T) []mapPlanV2Fixture {
	t.Helper()
	scenarios := []phraseScenarioFixture{
		{
			name: "rick_ross_scenario", language: "it",
			// The first three sentences are the exact subject facts already
			// pinned by BrainRust's chart contract tests. The short labels give
			// the scenario all five short buckets without inventing a script.
			phrases: []string{
				"Rick Ross",
				"Il rapper di Miami",
				"Nel 2015 Rick Ross ha venduto 1500 dischi",
				"Nel 2016 ne ha venduti 1200",
				"La sua ascesa",
				"Un impero costruito sulla musica",
				"Nel 2018 ne ha venduti 1800",
				"La sua storia continua",
			},
			planID: "rick-ross-scenario-plan", videoID: "rick-ross-scenario-video", projectID: "phrase-scenario-project",
		},
		{
			name: "economy_scenario", language: "it",
			// Eight of the fourteen phrases already certified by e2e_cert/T03
			// (Maps + Short + Long): four short cards and four long cards.
			phrases: []string{
				"Il mercato cambia rapidamente",
				"La crescita continua ancora",
				"Nuove opportunità stanno emergendo",
				"Il futuro appare diverso",
				"Le decisioni dei consumatori reagiscono ai prezzi",
				"Una politica monetaria prudente influenza il credito",
				"I ricavi crescono quando i prodotti raggiungono il mercato",
				"Le banche valutano i rischi prima di concedere fiducia",
			},
			planID: "economy-scenario-plan", videoID: "economy-scenario-video", projectID: "phrase-scenario-project",
		},
	}

	fixtures := make([]mapPlanV2Fixture, 0, len(scenarios))
	for _, scenario := range scenarios {
		canvas := GoldenOverlayCanvas
		canvas.MaxPhraseOverlays = len(scenario.phrases)
		canvas.MaxOverlaysPerScene = 1
		canvas.OverlayCategories = map[scriptpkg.OverlayCategory]scriptpkg.Toggle{
			scriptpkg.OverlayCategoryPhrases: scriptpkg.ToggleEnabled,
			scriptpkg.OverlayCategoryMaps:    scriptpkg.ToggleDisabled,
			// This corpus certifies phrase selection. Numeric categories are
			// disabled so a narrated year cannot consume the one visual slot
			// reserved for the phrase in that scene.
			scriptpkg.OverlayCategoryNumbers: scriptpkg.ToggleDisabled,
		}
		shortCount := 0
		for _, phrase := range scenario.phrases {
			if len(strings.Fields(phrase)) <= 5 {
				shortCount++
			}
		}
		canvas.AnimationCounts = map[string]int{
			"short_important_phrase": shortCount,
			// Keep each phrase standalone so the scenario certifies selection,
			// not chain coalescing.
			"chain_disabled": 1,
		}
		fixtures = append(fixtures, mapPlanV2Fixture{
			name: scenario.name, result: phraseScenarioResult(t, scenario), language: scenario.language,
			canvas: canvas, planID: scenario.planID, videoID: scenario.videoID, projectID: scenario.projectID,
		})
	}
	return fixtures
}

func phraseScenarioResult(t *testing.T, scenario phraseScenarioFixture) *GenerateResult {
	t.Helper()
	result := mapPlanFixtureResult()
	result.SourceLanguage = scenario.language
	result.Editorial.SourceLanguage = string(scenario.language)
	result.Scenes = nil
	result.ResolvedScenes = nil
	result.EntityTimeline = nil

	var timelineStartUS int64
	for index, text := range scenario.phrases {
		words := strings.Fields(text)
		require.NotEmpty(t, words, "scenario %s phrase %d is empty", scenario.name, index)
		durationUS := int64(len(words)) * phraseScenarioWordDurationUS
		timings := make([]capabilityaudio.SpeechWordTiming, len(words))
		for wordIndex, word := range words {
			timings[wordIndex] = capabilityaudio.SpeechWordTiming{
				Index: wordIndex, Text: word,
				StartUS: int64(wordIndex) * phraseScenarioWordDurationUS,
				EndUS:   int64(wordIndex+1) * phraseScenarioWordDurationUS,
			}
		}
		timing := capabilityaudio.SpeechTimingArtifact{
			Version:      capabilityaudio.SpeechTimingVersion,
			Provider:     "phrase_scenario_fixture",
			BoundaryMode: capabilityaudio.BoundaryWord,
			Language:     string(scenario.language),
			TextSHA256:   fmt.Sprintf("%s-text-%d", scenario.name, index),
			AudioSHA256:  fmt.Sprintf("%s-audio-%d", scenario.name, index),
			DurationUS:   durationUS,
			Words:        timings,
		}
		sceneID := fmt.Sprintf("scene-%d", index)
		result.Scenes = append(result.Scenes, Scene{
			ID: sceneID, Index: index, DurationMS: durationUS / 1000,
			ShortPhraseOverlay: true,
			Text:               map[Language]string{scenario.language: text},
			Voiceover: map[Language]AudioReference{
				scenario.language: {
					ID: "vo-" + sceneID, Duration: float64(durationUS) / 1_000_000,
					Timing: &timing,
				},
			},
		})
		result.ResolvedScenes = append(result.ResolvedScenes, ResolvedScene{
			ID: sceneID, Index: index, TimelineStartUS: timelineStartUS, DurationUS: durationUS,
		})
		timelineStartUS += durationUS
	}
	return result
}

// overlayPlanV2Fixtures is the full golden set: the existing map/phrase
// projection fixtures plus the two PHRASEMOT-10 scenarios.
func overlayPlanV2Fixtures(t *testing.T) []mapPlanV2Fixture {
	t.Helper()
	fixtures := append([]mapPlanV2Fixture(nil), mapPlanV2Fixtures(t)...)
	return append(fixtures, phraseScenarioV2Fixtures(t)...)
}

// TestPhraseScenarioPlansCertifySelection is the offline E2E acceptance test
// for the two named scenarios: the real semantic-engine compiles the complete
// script projection, and every phrase carries an explicit, class-compatible
// motion with the selection telemetry the wave introduced.
func TestPhraseScenarioPlansCertifySelection(t *testing.T) {
	compiler := newRustOverlayPlanFixtureCompiler(t)
	if compiler == nil {
		t.Skip("semantic-engine binary not installed; set VELOX_RUST_SEMANTIC_ENGINE_PATH to certify the phrase scenarios")
	}
	for _, fixture := range phraseScenarioV2Fixtures(t) {
		fixture := fixture
		t.Run(fixture.name, func(t *testing.T) {
			request := buildMapPlanV2RequestForFixture(t, fixture)
			plan, err := compileOverlayPlanWithMotionOffset(context.Background(), fixture.result, fixture.language,
				fixture.canvas, fixture.planID, fixture.videoID, fixture.projectID, nil, compiler)
			require.NoError(t, err)
			require.NotNil(t, plan)

			phrases := make([]capmodel.OverlayItem, 0, len(fixture.result.Scenes))
			for _, item := range plan.Items {
				if item.Kind == "text_phrase" && item.TemplateID == "IMPORTANT_PHRASE" {
					phrases = append(phrases, item)
				}
			}
			require.Len(t, phrases, len(fixture.result.Scenes), "every scenario scene must seal exactly one phrase")

			seen := make(map[string]struct{}, len(phrases))
			for _, item := range phrases {
				require.NotEmpty(t, item.MotionID, "phrase %q reached the renderer without a motion", item.Text)
				require.NotContains(t, seen, item.MotionID, "phrase %q repeated motion %q", item.Text, item.MotionID)
				seen[item.MotionID] = struct{}{}

				require.Equal(t, "phrase_selection_policy.v2", item.Params["motion_selection_policy"])
				require.NotEmpty(t, item.Params["motion_family"])
				require.NotEmpty(t, item.Params["motion_family_policy"])
				require.NotEmpty(t, item.Params["motion_catalog_digest"])

				words := len(strings.Fields(item.Text))
				if words <= 5 {
					bucket := request.Canvas.ShortPhraseMotionsByWord[fmt.Sprint(words)]
					require.Contains(t, bucket, item.MotionID,
						"short phrase %q (%d words) selected a motion outside its bucket", item.Text, words)
				} else {
					require.Contains(t, request.Canvas.LongPhraseMotions, item.MotionID,
						"long phrase %q (%d words) selected a motion outside the long pool", item.Text, words)
				}
			}
		})
	}
}

// TestPhraseScenarioCompilationReplaysIdentically pins the replay guarantee on
// the full scenario: the same projection and seed produce the same sealed plan.
func TestPhraseScenarioCompilationReplaysIdentically(t *testing.T) {
	compiler := newRustOverlayPlanFixtureCompiler(t)
	if compiler == nil {
		t.Skip("semantic-engine binary not installed; set VELOX_RUST_SEMANTIC_ENGINE_PATH to certify the phrase scenarios")
	}
	for _, fixture := range phraseScenarioV2Fixtures(t) {
		fixture := fixture
		t.Run(fixture.name, func(t *testing.T) {
			first, err := compileOverlayPlanWithMotionOffset(context.Background(), fixture.result, fixture.language,
				fixture.canvas, fixture.planID, fixture.videoID, fixture.projectID, nil, compiler)
			require.NoError(t, err)
			second, err := compileOverlayPlanWithMotionOffset(context.Background(), fixture.result, fixture.language,
				fixture.canvas, fixture.planID, fixture.videoID, fixture.projectID, nil, compiler)
			require.NoError(t, err)
			firstRaw, err := json.Marshal(first)
			require.NoError(t, err)
			secondRaw, err := json.Marshal(second)
			require.NoError(t, err)
			require.JSONEq(t, string(firstRaw), string(secondRaw), "the scenario plan must replay byte-identically")
		})
	}
}
