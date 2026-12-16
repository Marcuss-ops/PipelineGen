package wiring

import (
	"fmt"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/persistence"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/sqlite/outbox"
	"go.uber.org/zap"
)

// ErrCanonicalMediaUnavailable marks an admin command that requires the
// PostgreSQL media SSOT but was started without the canonical AssetCommitter.
var ErrCanonicalMediaUnavailable = fmt.Errorf("canonical media AssetCommitter is unavailable")

// ComposeAdmin is the single composition point for admin CLI commands that
// read or write the canonical media catalog. It calls InitComposition and
// attaches the canonical AssetCommitter to the outbox dispatcher once, so no
// subcommand has to rebuild the dispatcher by hand.
func ComposeAdmin(cfg *config.Config, log *zap.Logger) (*ComposeRoot, func(), error) {
	root, _, cleanup, err := InitComposition(cfg, log)
	if err != nil {
		return nil, func() {}, err
	}
	if root == nil {
		cleanup()
		return nil, func() {}, fmt.Errorf("admin composition: nil root")
	}
	if committer, ok := root.CanonicalAssetWriter.(persistence.AssetCommitter); ok &&
		committer != nil &&
		root.DB != nil && root.DB.DB != nil &&
		root.Outbox != nil && root.Outbox.EventsRepo != nil {
		root.Outbox.Dispatcher = outbox.NewDispatcher(
			root.Outbox.EventsRepo,
			outbox.NewManager(root.DB.DB, log),
			log,
			committer,
		)
	}
	return root, cleanup, nil
}

// RequireCanonicalMediaCommitter fails closed when the canonical media backend
// is not configured. Callers wrap the error with their own prerequisite marker
// when the CLI exit code must be 2.
func RequireCanonicalMediaCommitter(root *ComposeRoot) (persistence.AssetCommitter, error) {
	if root == nil {
		return nil, fmt.Errorf("%w: composition root is nil; enable PIPELINEGEN_MEDIA_POSTGRES_ENABLED and configure PIPELINEGEN_MEDIA_POSTGRES_DSN", ErrCanonicalMediaUnavailable)
	}
	committer, ok := root.CanonicalAssetWriter.(persistence.AssetCommitter)
	if !ok || committer == nil || root.DB == nil || root.DB.DB == nil || root.MediaPostgres == nil {
		return nil, fmt.Errorf("%w: enable PIPELINEGEN_MEDIA_POSTGRES_ENABLED and configure PIPELINEGEN_MEDIA_POSTGRES_DSN", ErrCanonicalMediaUnavailable)
	}
	return committer, nil
}
