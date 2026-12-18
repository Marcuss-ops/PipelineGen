package wiring

import (
	"context"
	"fmt"
	"time"

	admincap "github.com/Marcuss-ops/PipelineGen/internal/capabilities/admin"
	kernobs "github.com/Marcuss-ops/PipelineGen/internal/kernel/observability"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/httpserver"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/httpserver/middleware"
	perfstore "github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/performance"
	"go.uber.org/zap"
)

type failureDenominatorAdminReader struct{ source *perfstore.Source }

func (r failureDenominatorAdminReader) FailureDenominators(ctx context.Context, jobType string, since, until time.Time, limit int) (kernobs.FailureDenominatorReport, error) {
	return r.source.FailureDenominators(ctx, perfstore.FailureDenominatorFilter{JobType: jobType, Since: since, Until: until, Limit: limit})
}

func registerFailureDenominatorsAdminModule(registry *httpserver.Registry, log *zap.Logger, cfg *config.Config, root *ComposeRoot) error {
	var reader admincap.FailureDenominatorReader
	if root != nil && root.ObservabilityDB != nil && root.ObservabilityDB.DB != nil {
		jobsDB := root.JobsDB
		if jobsDB == nil {
			jobsDB = root.DB
		}
		if jobsDB != nil && jobsDB.DB != nil {
			source, err := perfstore.NewSource(jobsDB.DB, root.ObservabilityDB.DB)
			if err != nil {
				return fmt.Errorf("create performance source: %w", err)
			}
			reader = failureDenominatorAdminReader{source: source}
		}
	}
	if reader == nil {
		log.Warn("failure denominator admin API mounted without data source; requests will fail closed")
	}
	handler := admincap.NewFailureDenominatorsHandler(reader, log)
	mod := httpserver.NewRouteModule(
		"admin-failure-denominators",
		func() bool { return true },
		"/admin/performance",
		handler,
		log,
		httpserver.WithMiddleware(middleware.RequireAdminToken(cfg, log)),
	)
	if err := tryRegisterModuleStrict(registry, log, mod, WithRegistrationPoint("register.AdminFailureDenominators")); err != nil {
		return fmt.Errorf("register failure denominator admin API: %w", err)
	}
	log.Info("failure denominator admin API registered", zap.String("path", "/api/admin/performance/failure-denominators"))
	return nil
}
