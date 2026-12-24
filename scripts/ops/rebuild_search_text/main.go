// Command rebuild_search_text recomposes media_assets.search_text for a list
// of asset ids through the canonical pgmedia.SearchTextRebuilder, then
// enqueues the canonical asset.index.requested event so PostgresIndexWorker
// re-embeds the new document.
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
	os.Exit(mediareindex.RunSearchText(os.Args[1:]))
}
