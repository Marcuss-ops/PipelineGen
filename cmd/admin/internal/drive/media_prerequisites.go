package drive

import (
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/doctor"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/config"
)

// CanonicalMediaWriteCommands are the admin subcommands that enqueue catalog
// mutations and therefore require the PostgreSQL media SSOT + canonical
// AssetCommitter. They fail before opening Drive or scanning any folder.
var CanonicalMediaWriteCommands = map[string]bool{
	"onboard-folder":      true,
	"ingest-stock-folder": true,
	"index-drive-clip":    true,
}

// requireCanonicalMediaDB returns doctor.ErrPrerequisites (exit code 2) when
// the media PostgreSQL plane is not configured.
func requireCanonicalMediaDB(cfg *config.Config) error {
	if cfg == nil || !cfg.MediaPostgreSQL.Enabled || strings.TrimSpace(cfg.MediaPostgreSQL.DSN) == "" {
		return fmt.Errorf(
			"%w: canonical media AssetCommitter is unavailable; enable PIPELINEGEN_MEDIA_POSTGRES_ENABLED and configure PIPELINEGEN_MEDIA_POSTGRES_DSN before opening Drive",
			doctor.ErrPrerequisites,
		)
	}
	return nil
}
