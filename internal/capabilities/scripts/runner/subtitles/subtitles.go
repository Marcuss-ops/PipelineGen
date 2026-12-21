// Package subtitles owns the final-job fixed-media subtitle policy: which
// protected intro/mid/outro clip needs a localized render, in which language,
// and with which burned caption. It reads a narrow Source and depends on a
// narrow Port; it never sees the whole GenerateResult or the Runner.
package subtitles

import (
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/finaljob"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/renderunits"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// Source is the read-only projection the subtitle policy needs.
type Source struct {
	Scenes           []contract.Scene
	LocalizedRenders []contract.LocalizedRenderResult
	Subtitles        *scriptpkg.VideoSubtitlesSpec
}

// Port is the narrow seam the policy reads through. Implementations live at
// the run boundary; the policy itself stays pure and testable.
type Port interface {
	FixedMediaNeedsRender(req contract.GenerateRequest, scene contract.Scene) bool
	CaptionText(req contract.GenerateRequest, scene contract.Scene) string
	CertifiedLocalRender(sceneID, clipID, language string, placementIndex int, sourceInUS, sourceOutUS int64) bool
}

// Job is one fixed-media subtitle render the caller must execute.
type Job struct {
	Scene          contract.Scene
	Language       contract.Language
	Text           string
	SourceText     string
	ClipID         string
	ClipAssetID    string
	ClipSHA256     string
	ClipDurationMS int64
	PlacementIndex int
	SourceInUS     int64
	SourceOutUS    int64
}

// BuildPlan resolves the language and enumerates the uncertified fixed-media
// units. A disabled subtitle request or a run without a protected clip is a
// no-op, not an error.
func BuildPlan(req contract.GenerateRequest, source Source, port Port) ([]Job, error) {
	if source.Subtitles == nil || !source.Subtitles.Enabled || port == nil {
		return nil, nil
	}
	needsRender := false
	for i := range source.Scenes {
		scene := source.Scenes[i]
		if !port.FixedMediaNeedsRender(req, scene) {
			continue
		}
		if len(renderunits.RenderUnitsForScene(scene)) > 0 {
			needsRender = true
			break
		}
	}
	if !needsRender {
		return nil, nil
	}
	if len(req.Languages) > 1 {
		return nil, fmt.Errorf("subtitle render plan requires one output language per invocation; got %d targets", len(req.Languages))
	}
	languages, err := renderLanguages(req, source.LocalizedRenders)
	if err != nil {
		return nil, fmt.Errorf("resolve render language: %w", err)
	}
	if len(languages) == 0 {
		return nil, nil
	}
	jobs := make([]Job, 0, len(source.Scenes)*len(languages))
	for _, lang := range languages {
		for _, scene := range source.Scenes {
			if !port.FixedMediaNeedsRender(req, scene) {
				continue
			}
			for _, unit := range renderunits.RenderUnitsForScene(scene) {
				if unit.Clip == nil || strings.TrimSpace(unit.Clip.ID) == "" {
					continue
				}
				sourceInMS, sourceOutMS, _ := renderunits.LocalizedRenderUnitWindow(unit)
				sourceInUS, sourceOutUS := sourceInMS*1000, sourceOutMS*1000
				if port.CertifiedLocalRender(scene.ID, unit.Clip.ID, string(lang), unit.ClipIndex, sourceInUS, sourceOutUS) {
					continue
				}
				clipID, clipAssetID, clipSHA256, clipDurationMS := renderunits.LocalizedRenderUnitClipFields(unit)
				jobs = append(jobs, Job{
					Scene:          scene,
					Language:       lang,
					Text:           renderunits.FixedCaptionText(scene, req.SourceLanguage, lang),
					SourceText:     strings.TrimSpace(scene.Text[req.SourceLanguage]),
					ClipID:         clipID,
					ClipAssetID:    clipAssetID,
					ClipSHA256:     clipSHA256,
					ClipDurationMS: clipDurationMS,
					PlacementIndex: unit.ClipIndex,
					SourceInUS:     sourceInUS,
					SourceOutUS:    sourceOutUS,
				})
			}
		}
	}
	return jobs, nil
}

func renderLanguages(req contract.GenerateRequest, renders []contract.LocalizedRenderResult) ([]contract.Language, error) {
	candidates := make([]contract.Language, 0, len(renders))
	for _, rendered := range renders {
		if !finaljob.LocalizedRenderIsCertifiedClip(rendered) {
			continue
		}
		candidates = append(candidates, rendered.Language)
	}
	var languages []contract.Language
	if len(req.Languages) > 0 {
		for _, target := range req.Languages {
			if strings.TrimSpace(string(target)) == "" {
				continue
			}
			resolved, err := renderunits.ResolveOutputLanguage(target, "", candidates)
			if err != nil {
				return nil, err
			}
			return []contract.Language{resolved}, nil
		}
	}
	resolved, err := renderunits.ResolveOutputLanguage("", req.SourceLanguage, candidates)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(resolved)) != "" {
		languages = append(languages, resolved)
	}
	return languages, nil
}
