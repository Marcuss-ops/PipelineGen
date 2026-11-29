// Package scriptgeneration — script_contract_seams.go consolidates the small
// cross-cutting policy seams that were previously one file each. Ownership and
// behavior are unchanged; the consolidation reduces same-package micro-files.
package scriptgeneration

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/buildinfo"
)

// attachBuildIdentity stamps the durable result with the executable digest and
// the BrainRust release it consumed. Both fields are observable in the job
// report, so a result can never be attributed to an unknown binary.
func attachBuildIdentity(result *contract.GenerateResult) {
	if result == nil {
		return
	}
	identity := buildinfo.Current()
	result.BinarySHA256 = strings.TrimSpace(identity.BinarySHA256)
	rust := currentRustReleaseIdentity()
	result.RustRelease = rust.Version
	result.RustGitSHA = rust.GitSHA
	result.RustBinarySHA256 = rust.BinarySHA256
}

// rustReleaseIdentity is the BrainRust provenance a durable result must carry:
// the release version, the worktree commit the binary was built from and the
// installed semantic-engine digest. The manifest is the primary source because
// it is written by the same build that installs the binary; the legacy
// .rust-release stamp is the fallback for hosts that only have version/git_sha.
type rustReleaseIdentity struct {
	Version      string
	GitSHA       string
	BinarySHA256 string
}

func currentRustReleaseIdentity() rustReleaseIdentity {
	identity := rustReleaseIdentity{}
	if release := strings.TrimSpace(os.Getenv("BRAINRUST_RELEASE")); release != "" {
		identity.Version = release
	}
	manifestPath := strings.TrimSpace(os.Getenv("BRAINRUST_RELEASE_MANIFEST"))
	if manifestPath == "" {
		manifestPath = filepath.Join("bin", "BRAINRUST_RELEASE.json")
	}
	if data, err := os.ReadFile(manifestPath); err == nil {
		var manifest struct {
			Version  string            `json:"version"`
			GitSHA   string            `json:"git_sha"`
			Binaries map[string]string `json:"binaries"`
		}
		if err := json.Unmarshal(data, &manifest); err == nil {
			if identity.Version == "" {
				identity.Version = strings.TrimSpace(manifest.Version)
			}
			identity.GitSHA = strings.TrimSpace(manifest.GitSHA)
			identity.BinarySHA256 = strings.ToLower(strings.TrimSpace(manifest.Binaries["semantic-engine"]))
		}
	}
	if identity.Version == "" || identity.GitSHA == "" {
		data, err := os.ReadFile(filepath.Join("bin", ".rust-release"))
		if err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
				if !ok {
					continue
				}
				switch strings.TrimSpace(key) {
				case "version":
					if identity.Version == "" {
						identity.Version = strings.TrimSpace(value)
					}
				case "git_sha":
					if identity.GitSHA == "" {
						identity.GitSHA = strings.TrimSpace(value)
					}
				}
			}
		}
	}
	return identity
}

// vidRushEntityImageOwnsDiscovery names the one owner of entity-image query
// generation, candidate discovery and selection for a plan.
//
// The VidRush entity-image lane owns those decisions when all of these hold:
// the internet-images provider is enabled, the entity-image surface is
// enabled, the entity-image scope is per-scene, and image search is not
// disabled. In that mode the semantic production plan must exit: running both
// flows against the same identities lets two different
// query/candidate/verdict/selection pipelines disagree.
//
// EntityImages.Enabled is required explicitly: PerScene() is derived from the
// scope alone, so a plan that switched the entity surface off but left the
// scope at "per_scene" would otherwise suppress the semantic batch and leave
// the run with no discovery owner at all.
//
// The semantic plan remains the fallback for overlay-only plans (entity scope
// without per-scene images), where the VidRush lane does not run.
func vidRushEntityImageOwnsDiscovery(plan mediadomain.MediaPlanSpec) bool {
	if !plan.ProviderPolicy.InternetImages.AsBool() {
		return false
	}
	if !plan.Extraction.EntityImages.Enabled {
		return false
	}
	if !plan.Extraction.EntityImages.PerScene() {
		return false
	}
	return plan.Extraction.ImageSearchMode != mediadomain.ImageSearchModeDisabled
}

// semanticSearchBatchDisabled is the explicit caller opt-out for visual asset
// discovery. It is separate from the VidRush ownership rule: a disabled media
// plan has no retrieval owner because the caller requested no media search.
func semanticSearchBatchDisabled(plan mediadomain.MediaPlanSpec) bool {
	return plan.Mode == mediadomain.MediaPlanModeDisabled
}

const (
	// EntityImageDecisionSemanticPlanner is the fallback owner when the media
	// pipeline does not request an entity-image surface. The semantic plan may
	// bind verified, content-addressed hits.
	EntityImageDecisionSemanticPlanner contract.EntityImageDecisionOwner = "semantic_planner"
	// EntityImageDecisionMediaPipeline is the owner whenever the run requests
	// an entity-image surface. Discovery, verdicts, selection and binding all
	// belong to the media pipeline/catalog; the semantic plan is a diagnostic
	// producer and must not bind a second image.
	EntityImageDecisionMediaPipeline contract.EntityImageDecisionOwner = "media_pipeline"
)

// ResolveEntityImageDecisionOwner is the one ownership rule for a run. It is
// deliberately based on the requested surface, not on whether a provider
// happened to return a hit: a fallback must not become an owner merely because
// the primary flow missed.
func ResolveEntityImageDecisionOwner(plan mediadomain.MediaPlanSpec) contract.EntityImageDecisionOwner {
	if plan.Extraction.EntityImageSurfaceEnabled() {
		return EntityImageDecisionMediaPipeline
	}
	return EntityImageDecisionSemanticPlanner
}

// recordSceneStage records one owner-measured (scene, stage) lifecycle on the
// Run bound to ctx; it is a no-op when no Run is bound (tests, dry runs). A
// non-nil err marks the entry failed with its stable error code.
func recordSceneStage(ctx context.Context, sceneID string, stage kernobs.SceneStage, times kernobs.SceneStageTimes, language string, err error) {
	kernobs.RecordSceneStage(ctx, sceneID, stage, times, language, "", err)
}
