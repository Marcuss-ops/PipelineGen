package script

import (
	"context"
	"fmt"
	"strings"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/finaljob"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/observability"
	"go.uber.org/zap"
)

// LocalClipCapable is the optional capability a local final submitter exposes:
// it answers whether THIS result is a clip-only plan it can join without
// losing overlays. It is used by finalization.mode=auto.
type LocalClipCapable interface {
	CanAssemble(result *scriptgen.GenerateResult) bool
}

type localClipReasonCapable interface {
	CanAssembleReason(result *scriptgen.GenerateResult) (bool, string)
}

// FinalizationModeSubmitter routes the final render to the configured owner:
//   - remote: the Master adapter (default, Producer/Master boundary);
//   - local:  the official clip-only local assembler (ST-02 / VS-17);
//   - auto:   local for clip-only plans without overlays, remote otherwise.
//
// It implements ONLY SubmitFinalJob on purpose: a mode switch never leaves a
// pending PREPARE identity for the other owner to adopt.
type FinalizationModeSubmitter struct {
	mode   string
	remote scriptgen.FinalJobSubmitter
	local  scriptgen.FinalJobSubmitter
	log    *zap.Logger
}

func NewFinalizationModeSubmitter(mode string, remote, local scriptgen.FinalJobSubmitter, log *zap.Logger) (*FinalizationModeSubmitter, error) {
	normalized := strings.ToLower(strings.TrimSpace(mode))
	switch normalized {
	case "", "remote":
		normalized = "remote"
	case "local", "auto":
	default:
		return nil, fmt.Errorf("finalization.mode=%q: want remote|local|auto", mode)
	}
	if normalized == "remote" {
		return nil, fmt.Errorf("finalization mode switch must not wrap remote with remote")
	}
	if normalized == "local" && local == nil {
		return nil, fmt.Errorf("finalization.mode=local requires the local clip submitter")
	}
	return &FinalizationModeSubmitter{mode: normalized, remote: remote, local: local, log: log}, nil
}

func (s *FinalizationModeSubmitter) SubmitFinalJob(ctx context.Context, runID string, req scriptgen.GenerateRequest, result *scriptgen.GenerateResult) (scriptgen.RemoteFinalJobResult, error) {
	if s == nil {
		return scriptgen.RemoteFinalJobResult{}, fmt.Errorf("finalization mode submitter is nil")
	}
	switch s.mode {
	case "local":
		if finaljob.NeedsStockWindowPreparation(req) {
			return scriptgen.RemoteFinalJobResult{}, fmt.Errorf("finalization.mode=local: mixed/stock plans (%q, %d stock bindings) must be rendered by the remote Master; use mode=auto or mode=remote", req.MediaMode, len(req.StockBindings))
		}
		ok, reason := s.localCanAssembleReason(result)
		if !ok {
			return scriptgen.RemoteFinalJobResult{}, fmt.Errorf("finalization.mode=local: result is not an assemblable clip-only plan (%s); use mode=auto to fall back to the Master", reason)
		}
		observability.FinalJobOwnerDecisionsTotal.WithLabelValues("local", "configured_local").Inc()
		return s.local.SubmitFinalJob(ctx, runID, req, result)
	case "auto":
		if finaljob.NeedsStockWindowPreparation(req) {
			if s.remote == nil {
				return scriptgen.RemoteFinalJobResult{}, fmt.Errorf("finalization.mode=auto: mixed/stock plan requires the remote Master and none is wired")
			}
			if s.log != nil {
				s.log.Info("finalization.mode=auto: mixed/stock plan routed to the remote Master",
					zap.String("run_id", runID),
					zap.String("reason_code", "needs_stock"),
					zap.String("media_mode", string(req.MediaMode)),
					zap.Int("stock_bindings", len(req.StockBindings)))
			}
			observability.FinalJobOwnerDecisionsTotal.WithLabelValues("remote", "needs_stock").Inc()
			return s.remote.SubmitFinalJob(ctx, runID, req, result)
		}
		ok, reason := s.localCanAssembleReason(result)
		if ok {
			if s.log != nil {
				s.log.Info("finalization.mode=auto: clip-only plan assembled locally",
					zap.String("run_id", runID),
					zap.String("reason_code", "clip_only"))
			}
			observability.FinalJobOwnerDecisionsTotal.WithLabelValues("local", "clip_only").Inc()
			return s.local.SubmitFinalJob(ctx, runID, req, result)
		}
		if s.remote == nil {
			return scriptgen.RemoteFinalJobResult{}, fmt.Errorf("finalization.mode=auto: local assembler cannot join this plan (%s) and no remote Master is wired", reason)
		}
		if s.log != nil {
			s.log.Info("finalization.mode=auto: plan needs the remote Master",
				zap.String("run_id", runID),
				zap.String("reason_code", "not_assemblable"),
				zap.String("reason", reason))
		}
		observability.FinalJobOwnerDecisionsTotal.WithLabelValues("remote", "not_assemblable").Inc()
		return s.remote.SubmitFinalJob(ctx, runID, req, result)
	default:
		if s.remote == nil {
			return scriptgen.RemoteFinalJobResult{}, fmt.Errorf("finalization.mode=%s: no remote Master wired", s.mode)
		}
		observability.FinalJobOwnerDecisionsTotal.WithLabelValues("remote", "configured_remote").Inc()
		return s.remote.SubmitFinalJob(ctx, runID, req, result)
	}
}

func (s *FinalizationModeSubmitter) localCanAssembleReason(result *scriptgen.GenerateResult) (bool, string) {
	if s == nil || s.local == nil {
		return false, "no local submitter wired"
	}
	if detailed, ok := s.local.(localClipReasonCapable); ok {
		return detailed.CanAssembleReason(result)
	}
	capable, ok := s.local.(LocalClipCapable)
	if !ok {
		return true, "ok"
	}
	if capable.CanAssemble(result) {
		return true, "ok"
	}
	return false, "not assemblable"
}
