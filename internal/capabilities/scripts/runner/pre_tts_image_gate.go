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
var (
	ErrPreTTSImageGate                   = errors.New("scriptgeneration: pre-TTS entity image gate failed")
	ErrPreTTSImageGateZeroEligiblePeople = errors.New("REQUIRED_ENTITY_IMAGES_ZERO_ENTITIES")
	ErrPreTTSImageGateMissingAsset       = errors.New("REQUIRED_ENTITY_IMAGES_MISSING_ASSET")
)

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
	annotationsCount := len(prepared.Annotations)
	personAnnotations := 0
	eligibleOccurrences := 0
	for _, annotations := range prepared.Annotations {
		if annotations == nil {
			continue
		}
		for _, entities := range [][]scriptpkg.AnnotatedEntity{annotations.PrimaryEntities, annotations.SecondaryEntities} {
			for _, entity := range entities {
				if !strings.EqualFold(strings.TrimSpace(entity.Type), "PERSON") {
					continue
				}
				personAnnotations++
				name := strings.TrimSpace(entity.CanonicalName)
				if name == "" {
					name = strings.TrimSpace(entity.Text)
				}
				if name != "" {
					names[strings.ToLower(name)] = struct{}{}
					eligibleOccurrences++
				}
			}
		}
	}
	if len(names) > 0 {
		// People exist, so this is no longer a deterministically empty image
		// surface. Once the VidRush join has produced segments, a strict run
		// with zero ready portraits is a DIFFERENT deterministic failure:
		// retrying the same annotations with the same voice cannot conjure an
		// asset (RJ-14).
		if len(prepared.Segments) > 0 {
			ready := 0
			for _, segment := range prepared.Segments {
				// Durable entity-catalog and in-run verified candidates are kept
				// in Candidates until the materializer projects the selected
				// portraits into SecondaryImages. They already carry the bytes
				// identity needed by downstream binding and must count here.
				ready += readyPortraitCount(segment.Assets.Candidates)
				ready += readyPortraitCount(segment.Assets.SecondaryImages)
				ready += readyPortraitCount(segment.Assets.GeneratedImages)
			}
			if ready == 0 {
				return fmt.Errorf("%w: %w (annotations=%d person_annotations=%d normalized_people=%d segments=%d ready_portraits=0): entity_images.required=true but no resolved PERSON has a ready portrait; refusing to pay TTS for a deterministically missing asset",
					ErrPreTTSImageGate, ErrPreTTSImageGateMissingAsset, annotationsCount, personAnnotations, len(names), len(prepared.Segments))
			}
		}
		return nil
	}
	return fmt.Errorf("%w: %w (annotations=%d person_annotations=%d normalized_people=%d eligible_occurrences=%d): entity_images.required=true but the resolved plan selected zero eligible PERSON occurrences; refusing to pay TTS for a deterministically empty image surface",
		ErrPreTTSImageGate, ErrPreTTSImageGateZeroEligiblePeople, annotationsCount, personAnnotations, len(names), eligibleOccurrences)
}

// readyPortraitCount counts only candidates that already carry readable
// content identity. A discovery hit with a query and no bytes is not a
// portrait the final job can bind.
func readyPortraitCount(candidates []scriptpkg.SegmentAssetCandidate) int {
	ready := 0
	for _, candidate := range candidates {
		if candidate.Purpose != scriptpkg.ImagePurposePortrait {
			continue
		}
		if strings.TrimSpace(candidate.ContentSHA256) != "" ||
			strings.TrimSpace(candidate.LocalPath) != "" ||
			strings.TrimSpace(candidate.DriveLink) != "" {
			ready++
		}
	}
	return ready
}
