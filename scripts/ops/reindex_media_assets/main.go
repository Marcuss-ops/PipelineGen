// Command reindex_media_assets enqueues the canonical asset.index.requested
// event for every asset of an ops job state file.
//
// Deprecated entry point (AC-09): the implementation lives in
// scripts/ops/mediareindex and the canonical command is
// scripts/ops/media_reindex. Kept as a thin wrapper for existing runbooks.
package main

import (
	"os"

	"github.com/Marcuss-ops/PipelineGen/scripts/ops/mediareindex"
)

func main() {
	os.Exit(mediareindex.RunEmbeddings(os.Args[1:]))
}
