package stockpipeline

// stockPipelineRuntimeMode records which constructor owns a Service. Keeping
// this distinction on the service makes it impossible for a fixture service
// to silently enter the strict production orchestrator path.
type stockPipelineRuntimeMode uint8

const (
	stockPipelineProductionMode stockPipelineRuntimeMode = iota
	stockPipelineTestMode
)

// NewProductionStockPipeline constructs the service used by the live
// composition root. Its dependency validation is deliberately fail-closed:
// no publisher, finalizer, dispatcher, source stager, probe, projection, or
// durable state dependency is replaced with a fixture default.
func NewProductionStockPipeline(deps Deps) (*Service, error) {
	service, err := newStockPipelineService(deps)
	if err != nil {
		return nil, err
	}
	service.runtimeMode = stockPipelineProductionMode
	return service, nil
}

func newStockPipelineService(deps Deps) (*Service, error) {
	return newService(deps)
}
