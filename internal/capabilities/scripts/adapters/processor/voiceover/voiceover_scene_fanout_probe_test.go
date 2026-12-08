package voiceover

import (
	"context"
	"errors"
	"strings"
	"testing"

	voiceoversvc "github.com/Marcuss-ops/PipelineGen/internal/capabilities/voiceover/service"
)

type probeItemExecutor struct {
	probeErr   error
	probeCalls int
	execCalls  int
	probeText  string
	probeVoice string
}

func (p *probeItemExecutor) ProbeTTSProvider(_ context.Context, _, voice, text string) error {
	p.probeCalls++
	p.probeText = text
	p.probeVoice = voice
	return p.probeErr
}

func (p *probeItemExecutor) Execute(_ context.Context, item *voiceoversvc.GenerateVoiceoverItemCommand) (*voiceoversvc.VoiceoverItemResult, error) {
	p.execCalls++
	return &voiceoversvc.VoiceoverItemResult{Status: voiceoversvc.StatusCompleted, Language: item.Language}, nil
}

var _ voiceoversvc.VoiceoverItemExecutor = (*probeItemExecutor)(nil)

func probeTestItems() []VoiceoverSceneInput {
	return []VoiceoverSceneInput{
		{SceneIndex: 0, Text: "short scene", Voice: "it-IT-DiegoNeural", Filename: "scene-0.mp3"},
		{SceneIndex: 1, Text: strings.Repeat("parola ", 30) + "fine.", Voice: "it-IT-DiegoNeural", Filename: "scene-1.mp3"},
	}
}

// The provider is probed ONCE per batch, before any scene is executed, with the
// real voice and a short prefix of the real text (the language gate must hear
// the language the run will speak).
func TestSceneFanoutProbesOnceBeforeExecutingAnyScene(t *testing.T) {
	exec := &probeItemExecutor{}
	items := probeTestItems()

	outcomes := RunVoiceoverSceneFanout(context.Background(), exec, "it", items, 2)

	if exec.probeCalls != 1 {
		t.Fatalf("probe calls = %d, want 1 per batch", exec.probeCalls)
	}
	if exec.probeVoice != "it-IT-DiegoNeural" {
		t.Fatalf("probe voice = %q, want the batch voice", exec.probeVoice)
	}
	if words := len(strings.Fields(exec.probeText)); words == 0 || words > 12 {
		t.Fatalf("probe text has %d words, want a non-empty prefix of at most 12", words)
	}
	if exec.execCalls != len(items) {
		t.Fatalf("exec calls = %d, want %d after a successful probe", exec.execCalls, len(items))
	}
	for _, outcome := range outcomes {
		if outcome.Status != "completed" {
			t.Fatalf("outcome %d = %+v, want completed", outcome.SceneIndex, outcome)
		}
	}
}

// A blocked provider is one fact, not six: every scene must fail before the
// fanout spends the per-scene timeout, and the error must say PROVIDER_UNAVAILABLE.
func TestSceneFanoutStopsBeforeAnySceneWhenTheProbeFails(t *testing.T) {
	exec := &probeItemExecutor{probeErr: errors.New("context deadline exceeded")}
	items := probeTestItems()

	outcomes := RunVoiceoverSceneFanout(context.Background(), exec, "it", items, 2)

	if exec.probeCalls != 1 {
		t.Fatalf("probe calls = %d, want 1", exec.probeCalls)
	}
	if exec.execCalls != 0 {
		t.Fatalf("exec calls = %d, want 0 when the probe fails", exec.execCalls)
	}
	if len(outcomes) != len(items) {
		t.Fatalf("outcomes = %d, want %d (input order preserved)", len(outcomes), len(items))
	}
	for index, outcome := range outcomes {
		if outcome.SceneIndex != items[index].SceneIndex {
			t.Fatalf("outcome %d scene index = %d, want %d", index, outcome.SceneIndex, items[index].SceneIndex)
		}
		if outcome.Status != "failed" || !strings.Contains(outcome.Error, "PROVIDER_UNAVAILABLE") {
			t.Fatalf("outcome %d = %+v, want a PROVIDER_UNAVAILABLE failure", index, outcome)
		}
	}
}

// Zero is the documented escape hatch for a provider incident: no probe, and
// the fanout keeps its pre-probe contract.
func TestSceneFanoutProbeCanBeDisabled(t *testing.T) {
	t.Setenv("VELOX_VOICEOVER_TTS_PROBE_TIMEOUT_SEC", "0")
	exec := &probeItemExecutor{probeErr: errors.New("must not be called")}
	items := probeTestItems()

	_ = RunVoiceoverSceneFanout(context.Background(), exec, "it", items, 2)

	if exec.probeCalls != 0 {
		t.Fatalf("probe calls = %d, want 0 when disabled", exec.probeCalls)
	}
	if exec.execCalls != len(items) {
		t.Fatalf("exec calls = %d, want %d when the probe is disabled", exec.execCalls, len(items))
	}
}
