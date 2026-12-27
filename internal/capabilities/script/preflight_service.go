package script

import (
	"context"

	"sync"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	scriptports "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/ports"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// PreflightService owns the preflight reader surface and report construction
// (SG-09). HandlerGenerate keeps its legacy fields for test-literal
// compatibility, but the report-building path goes through this service so the
// handler itself no longer knows how to orchestrate readers.
type PreflightService struct {
	h  *HandlerGenerate
	mu sync.Mutex
}

func newPreflightService(h *HandlerGenerate) *PreflightService {
	return &PreflightService{h: h}
}

func (s *PreflightService) Report(ctx context.Context, env *scriptpkg.GenerationEnvelopeV2) preflightReport {
	return s.h.buildPreflightReport(ctx, env)
}

func (s *PreflightService) SetAssetPreflight(reader AssetPreflightReader) {
	s.h.SetAssetPreflight(reader)
}

func (s *PreflightService) SetSubtitlePreflight(prober scriptgen.ClipSubtitleProber) {
	s.h.SetSubtitlePreflight(prober)
}

func (s *PreflightService) SetStockPreflight(reader StockPreflightReader, folders StockFolderPreflightReader) {
	s.h.SetStockPreflight(reader, folders)
}

func (s *PreflightService) SetPublishingPreflight(reader PublishingTargetPreflightReader) {
	s.h.SetPublishingPreflight(reader)
}

func (s *PreflightService) SetRecentScriptsPreflight(reader scriptports.RecentNarrativeReader) {
	s.h.SetRecentScriptsPreflight(reader)
}

func (s *PreflightService) SetRecentFailedSubmitPreflight(reader RecentFailedSubmitReader) {
	s.h.SetRecentFailedSubmitPreflight(reader)
}

func (s *PreflightService) SetSemanticProbe(probe SemanticEngineProbe) {
	s.h.SetSemanticProbe(probe)
}
