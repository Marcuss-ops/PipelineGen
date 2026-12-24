package finalization

import kf "github.com/Marcuss-ops/PipelineGen/internal/kernel/finalization"

type ArtifactRequirement = kf.ArtifactRequirement

const (
	ArtifactRequirementInvalid  = kf.ArtifactRequirementInvalid
	ArtifactRequirementRequired = kf.ArtifactRequirementRequired
	ArtifactRequirementOptional = kf.ArtifactRequirementOptional
)
