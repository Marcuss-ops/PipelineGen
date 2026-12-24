package finalization

import kf "github.com/Marcuss-ops/PipelineGen/internal/kernel/finalization"

type PublishAction = kf.PublishAction

const (
	PublishCreated = kf.PublishCreated
	PublishUpdated = kf.PublishUpdated
	PublishSkipped = kf.PublishSkipped
	PublishRenamed = kf.PublishRenamed
	PublishReused  = kf.PublishReused
)
