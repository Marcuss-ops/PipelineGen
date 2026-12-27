package payloadcheck

import (
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func requiredEntityEnvelope() *scriptpkg.GenerationEnvelopeV2 {
	env := envelopeWithExtraction(media.ImageSearchModeAutomatic, true)
	env.Items[0].MediaPlan.ProviderPolicy.InternetImages = media.MediaToggleEnabled
	env.Items[0].MediaPlan.Extraction.EntityImages.Required = true
	env.Items[0].MediaPlan.Extraction.EntityImages.EntityTypes = []string{"person"}
	return env
}

func TestRequiredEntityImagesRejectsDisabledInternetImageProvider(t *testing.T) {
	env := requiredEntityEnvelope()
	env.Items[0].MediaPlan.ProviderPolicy.InternetImages = media.MediaToggleDisabled
	requireFinding(t, SubmissionErrors(env), "REQUIRED_ENTITY_IMAGES_WITHOUT_PROVIDER")
}

func TestOptionalEntityImagesRejectsProviderThatCannotRun(t *testing.T) {
	env := requiredEntityEnvelope()
	env.Items[0].MediaPlan.Extraction.EntityImages.Required = false
	env.Items[0].MediaPlan.ProviderPolicy.InternetImages = media.MediaToggleDisabled
	requireFinding(t, SubmissionErrors(env), "ENTITY_IMAGES_WITHOUT_PROVIDER")
}

func TestRequiredEntityImagesRejectsDisabledOverlay(t *testing.T) {
	env := requiredEntityEnvelope()
	env.Items[0].OverlayCategories = map[scriptpkg.OverlayCategory]scriptpkg.Toggle{
		scriptpkg.OverlayCategoryImages: scriptpkg.ToggleDisabled,
	}
	requireFinding(t, SubmissionErrors(env), "REQUIRED_ENTITY_IMAGES_WITHOUT_OVERLAY")
}

func TestRequiredEntityImagesRejectsDisabledSearch(t *testing.T) {
	env := requiredEntityEnvelope()
	env.Items[0].MediaPlan.Extraction.ImageSearchMode = media.ImageSearchModeDisabled
	requireFinding(t, SubmissionErrors(env), "REQUIRED_ENTITY_IMAGES_WITHOUT_SEARCH")
}

func TestRequiredEntityImagesRejectsStockOnlyWithoutALane(t *testing.T) {
	env := requiredEntityEnvelope()
	env.Items[0].MediaMode = scriptpkg.MediaModeStockOnly
	env.Items[0].MediaPlan.Extraction.EntityImages.EntityTypes = nil
	env.Items[0].MediaPlan.Extraction.EntityImages.UploadToDrive = false
	requireFinding(t, SubmissionErrors(env), "REQUIRED_ENTITY_IMAGES_IN_STOCK_ONLY")
}

func TestRequiredEntityImagesAcceptsStockOnlyWithDriveLane(t *testing.T) {
	env := requiredEntityEnvelope()
	env.Items[0].MediaMode = scriptpkg.MediaModeStockOnly
	env.Items[0].MediaPlan.Extraction.EntityImages.EntityTypes = nil
	env.Items[0].MediaPlan.Extraction.EntityImages.UploadToDrive = true
	for _, finding := range SubmissionErrors(env) {
		if strings.Contains(finding, "REQUIRED_ENTITY_IMAGES") {
			t.Fatalf("coherent stock_only + Drive entity lane was rejected: %s", finding)
		}
	}
}

func TestOptionalEntityImagesRejectDisabledOverlay(t *testing.T) {
	env := requiredEntityEnvelope()
	env.Items[0].MediaPlan.Extraction.EntityImages.Required = false
	env.Items[0].OverlayCategories = map[scriptpkg.OverlayCategory]scriptpkg.Toggle{
		scriptpkg.OverlayCategoryImages: scriptpkg.ToggleDisabled,
	}
	requireFinding(t, SubmissionErrors(env), "ENTITY_IMAGES_WITH_IMAGES_DISABLED")
}

func TestOptionalEntityImagesAreNotGated(t *testing.T) {
	env := requiredEntityEnvelope()
	env.Items[0].MediaPlan.Extraction.EntityImages.Required = false
	env.Items[0].OverlayCategories = map[scriptpkg.OverlayCategory]scriptpkg.Toggle{
		scriptpkg.OverlayCategoryImages: scriptpkg.ToggleDisabled,
	}
	for _, finding := range SubmissionErrors(env) {
		if strings.Contains(finding, "REQUIRED_ENTITY_IMAGES") {
			t.Fatalf("optional entity images were treated as a hard requirement: %s", finding)
		}
	}
}

func requireFinding(t *testing.T, findings []string, code string) {
	t.Helper()
	for _, finding := range findings {
		if strings.Contains(finding, code) {
			return
		}
	}
	t.Fatalf("findings %v missing %s", findings, code)
}
