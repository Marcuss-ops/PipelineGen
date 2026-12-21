package scheduling

import "time"

func registerAssemblyEntries(r *Registry) {
	// Fail-closed at composition time: a duplicate or invalid assembly
	// policy must never vanish into a swallowed error.
	mustRegister(r, JobPolicy{
		Completion:  CompletionDeclaration{JobType: TypeAssemblyPrepare, ArtifactOwnership: ArtifactOwnershipNone, FinalizationStrategy: FinalizationStrategyLegacyComplete},
		Description: "Prefetch and validate assembly source assets on Velox (up to 3-hour final videos)", Timeout: 6 * time.Hour,
		DefaultMaxRetries: 2, Queue: DefaultQueue, Concurrency: 2,
		RequiredCapabilities: []string{"assembly.prepare", "media.render"},
	})
	mustRegister(r, JobPolicy{
		Completion:  CompletionDeclaration{JobType: TypeAssemblyFinalize, ArtifactOwnership: ArtifactOwnershipWorkerSpine, FinalizationStrategy: FinalizationStrategyCompleteWithArtifacts},
		Description: "Finalize a prepared assembly on Velox (up to 3-hour final videos)", Timeout: 6 * time.Hour,
		DefaultMaxRetries: 2, Queue: DefaultQueue, Concurrency: 2,
		RequiredCapabilities: []string{"assembly.finalize", "media.render"},
	})
}
