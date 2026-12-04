package stockpipeline

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStockPipelineConstructorsRejectMissingConfiguration(t *testing.T) {
	_, err := NewProductionStockPipeline(Deps{})
	require.ErrorIs(t, err, ErrStockPipelineNilCfg)

	_, err = NewTestStockPipeline(Deps{})
	require.ErrorIs(t, err, ErrStockPipelineNilCfg)
}

// NewTestStockPipeline constructs a service for fixture and unit-test
// composition. The service keeps the same typed dependency contract, while
// its run path deliberately uses NewTestStockOrchestrator and its in-memory /
// noop fixture defaults. No test fixture can accidentally execute the strict
// production orchestrator.
func NewTestStockPipeline(deps Deps) (*Service, error) {
	if deps.Runtime.Cfg == nil {
		return nil, ErrStockPipelineNilCfg
	}
	if deps.Runtime.Log == nil {
		return nil, ErrStockPipelineNilLog
	}
	if deps.Media.Cutter == nil {
		return nil, ErrStockPipelineNilCutter
	}
	service := serviceFromDeps(deps)
	service.runtimeMode = stockPipelineTestMode
	return service, nil
}
