package payloadcheck

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// TestSemanticWarningsFlagsConcurrencyPinsBelowDefault pins the 2026-12-04
// speed wave finding: the recorded trilogy payloads declared concurrency=1 and
// render_concurrency=1, so the configured pools (3 scenes, 2 renders) were
// never exercised. The lint warning must name the pin and the inherited value.
func TestSemanticWarningsFlagsConcurrencyPinsBelowDefault(t *testing.T) {
	env := &scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{{
		ID:           "pinned",
		ScriptParams: scriptpkg.ScriptSpec{Concurrency: 1},
		Output:       scriptpkg.OutputSpec{Render: scriptpkg.VideoRenderSpec{RenderConcurrency: 1}},
	}}}

	warnings := SemanticWarnings(env)
	if len(warnings) != 2 {
		t.Fatalf("warnings = %v, want two CONCURRENCY_PIN_BELOW_DEFAULT findings", warnings)
	}
	joined := strings.Join(warnings, "\n")
	for _, want := range []string{
		"script_params.concurrency=1 is below the runtime default 3",
		"output.render.render_concurrency=1 is below the runtime default 2",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in:\n%s", want, joined)
		}
	}
}

// A payload at or above the runtime default, or one that omits the knob,
// inherits the configured pool and must not warn.
func TestSemanticWarningsAcceptsInheritedOrWideConcurrency(t *testing.T) {
	cases := map[string]*scriptpkg.GenerationEnvelopeV2{
		"omitted": {Items: []scriptpkg.GenerationItemV2{{ID: "inherit"}}},
		"at_default": {Items: []scriptpkg.GenerationItemV2{{
			ID:           "default",
			ScriptParams: scriptpkg.ScriptSpec{Concurrency: 3},
			Output:       scriptpkg.OutputSpec{Render: scriptpkg.VideoRenderSpec{RenderConcurrency: 2}},
		}}},
		"wider": {Items: []scriptpkg.GenerationItemV2{{
			ID:           "wide",
			ScriptParams: scriptpkg.ScriptSpec{Concurrency: 6},
			Output:       scriptpkg.OutputSpec{Render: scriptpkg.VideoRenderSpec{RenderConcurrency: 4}},
		}}},
	}
	for name, env := range cases {
		t.Run(name, func(t *testing.T) {
			for _, warning := range SemanticWarnings(env) {
				if strings.Contains(warning, "CONCURRENCY_PIN_BELOW_DEFAULT") {
					t.Fatalf("unexpected warning: %s", warning)
				}
			}
		})
	}
}
