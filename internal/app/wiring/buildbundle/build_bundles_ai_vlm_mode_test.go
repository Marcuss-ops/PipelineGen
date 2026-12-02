package buildbundle

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
)

func TestEntityImageVLMModeDoesNotShareOptionalCallsWithTextLane(t *testing.T) {
	for _, tc := range []struct {
		name, mode, visionURL, want string
	}{
		{name: "optional without vision lane", mode: "optional", want: "off"},
		{name: "unset without vision lane", want: "off"},
		{name: "optional dedicated vision lane", mode: "optional", visionURL: "http://127.0.0.1:11435", want: "optional"},
		{name: "required remains required", mode: "required", want: "required"},
		{name: "explicit off remains off", mode: "off", want: "off"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.Config{}
			cfg.External.EntityImageVLMMode = tc.mode
			cfg.External.OllamaVisionURL = tc.visionURL
			if got := entityImageVLMMode(cfg); got != tc.want {
				t.Fatalf("entityImageVLMMode() = %q, want %q", got, tc.want)
			}
		})
	}
}
