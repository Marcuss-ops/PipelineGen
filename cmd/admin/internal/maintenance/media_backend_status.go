package maintenance

import (
	"fmt"

	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/cli"
)

// RunMediaBackendStatus prints the effective media backend for maintenance
// commands. It never prints credentials or a full DSN.
func RunMediaBackendStatus(_ []string) error {
	cfg, _, cleanup, err := cli.AppLogger()
	if err != nil {
		return err
	}
	defer cleanup()
	fmt.Println(cli.MediaBackendStatusLine(cfg))
	return cli.RequireMediaPostgres(cfg)
}
