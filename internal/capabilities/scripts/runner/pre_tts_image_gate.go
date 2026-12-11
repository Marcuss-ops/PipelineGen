package runner

// pre_tts_image_gate.go — the entity-image gate that must run BEFORE TTS
// (ticket belen-stefano-postmortem/08, passo 2).
//
// The authoritative gate (finaljob.FinalJobEntityImageGate) runs after the
// plan is compiled, which is 5-7 minutes of LLM+TTS too late: four jobs died at
// COMPILING_AUDIO with "entity images were requested but the audit selected
// zero entity-image occurrences". The plan resolves the same annotations the
// final overlay plan consumes, so a `required=true` payload whose resolved plan
// selects no PERSON occurrence is already deterministically empty here.

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// ErrPreTTSImageGate is the typed failure of the pre-TTS entity-image gate.
var ErrPreTTSImageGate = errors.New("scriptgeneration: pre-TTS entity image gate failed")

// entityImagePolicy returns the explicit entity-image requirement. Only the
// opt-in strict contract arms the gate: the documented default keeps the
// text-card fallback for identities without a verified portrait.
func entityImagePolicy(req contract.GenerateRequest) (required bool) {
	return req.MediaPlan.Extraction.EntityImages.Required
}

// PreTTSImageGate refuses a strict entity-image run whose resolved plan has no
// selectable PERSON identity. The resolver is the same one the final job uses
// (the prepare annotations), not a second query.
func PreTTSImageGate(req contract.GenerateRequest, prepared PrepareResult) error {
	if !entityImagePolicy(req) {
		return nil
	}
	names := map[string]struct{}{}
	for _, annotations := range prepared.Annotations {
		if annotations == nil {
			continue
		}
		for _, entities := range [][]scriptpkg.AnnotatedEntity{annotations.PrimaryEntities, annotations.SecondaryEntities} {
			for _, entity := range entities {
				if !strings.EqualFold(strings.TrimSpace(entity.Type), "PERSON") {
					continue
				}
				name := strings.TrimSpace(entity.CanonicalName)
				if name == "" {
					name = strings.TrimSpace(entity.Text)
				}
				if name != "" {
					names[name] = struct{}{}
				}
			}
		}
	}
	if len(names) > 0 {
		return nil
	}
	return fmt.Errorf("%w: REQUIRED_ENTITY_IMAGES_ZERO_ENTITIES: entity_images.required=true but the resolved plan selected zero entity-image occurrences; refusing to pay TTS for a deterministically empty image surface", ErrPreTTSImageGate)
}
