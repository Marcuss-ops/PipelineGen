package payloadcheck

// required_entity_images.go — static contradictions that make an
// `entity_images.required=true` payload deterministically invalid.
//
// The final-job gate is correct but it runs after the plan is compiled, which
// is 5-7 minutes of LLM+TTS too late (ticket belen-stefano-postmortem/08). The
// checks here only cover contradictions that are visible in the payload
// itself; an empty catalogue is a runtime fact and stays the pre-TTS gate's
// job, so this file never queries a database.

import (
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// entityImageSurfaceErrors covers coherence findings that are visible in the
// payload and do not depend on the strict `required` mode. `required` decides
// whether the job fails when an image is missing; it does not decide whether
// the payload itself is coherent.
func entityImageSurfaceErrors(item *scriptpkg.GenerationItemV2, ref string) []string {
	if item == nil {
		return nil
	}
	extraction := item.MediaPlan.Extraction
	entity := extraction.EntityImages
	if !entity.Enabled && !extraction.EntityImageSurfaceEnabled() {
		return nil
	}
	toggle, ok := item.OverlayCategories[scriptpkg.OverlayCategoryImages]
	if !ok || toggle != scriptpkg.ToggleDisabled {
		return nil
	}
	code := "ENTITY_IMAGES_WITH_IMAGES_DISABLED"
	if entity.Required {
		code = "REQUIRED_ENTITY_IMAGES_WITHOUT_OVERLAY"
	}
	return []string{fmt.Sprintf("%s: %s: entity images are requested but overlay_categories.images=disabled; enable the images category or disable entity_images", ref, code)}
}

func requiredEntityImageSurfaceErrors(item *scriptpkg.GenerationItemV2, ref string) []string {
	if item == nil {
		return nil
	}
	entity := item.MediaPlan.Extraction.EntityImages
	if !entity.Required {
		return nil
	}
	var out []string
	if !entity.Enabled {
		out = append(out, fmt.Sprintf("%s: REQUIRED_ENTITY_IMAGES_DISABLED: entity_images.required=true requires entity_images.enabled=true", ref))
	}
	if strings.EqualFold(strings.TrimSpace(item.MediaPlan.Extraction.ImageSearchMode), media.ImageSearchModeDisabled) {
		out = append(out, fmt.Sprintf("%s: REQUIRED_ENTITY_IMAGES_WITHOUT_SEARCH: entity_images.required=true but image_search_mode=disabled", ref))
	}
	// stock_only owns the scene visual. Required entity portraits need an
	// explicit entity lane: either the catalog is uploaded through the Drive
	// lane or the payload names the entity types the catalogue must resolve.
	// Without either, the plan asks for a surface nothing produces.
	if item.MediaMode == scriptpkg.MediaModeStockOnly && !entity.UploadToDrive && len(entity.EntityTypes) == 0 {
		out = append(out, fmt.Sprintf("%s: REQUIRED_ENTITY_IMAGES_IN_STOCK_ONLY: media_mode=stock_only owns the visual; enable the entity-image lane (upload_to_drive or entity_types) or remove required", ref))
	}
	return out
}

func entityImageProviderErrors(item *scriptpkg.GenerationItemV2, ref string) []string {
	if item == nil || !item.MediaPlan.Extraction.EntityImages.Enabled {
		return nil
	}
	policy := item.MediaPlan.ProviderPolicy.InternetImages
	if policy == media.MediaToggleEnabled {
		return nil
	}
	policyText := strings.TrimSpace(string(policy))
	if policyText == "" || policy == media.MediaToggleDefault {
		policyText = "not enabled"
	}
	code := "ENTITY_IMAGES_WITHOUT_PROVIDER"
	if item.MediaPlan.Extraction.EntityImages.Required {
		code = "REQUIRED_ENTITY_IMAGES_WITHOUT_PROVIDER"
	}
	return []string{fmt.Sprintf("%s: %s: entity_images.enabled=true but provider_policy.internet_images=%s; set it to enabled", ref, code, policyText)}
}
