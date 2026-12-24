// Command media_reindex is the canonical media-index maintenance command
// (AC-09). It owns the shared implementation that previously lived twice in
// scripts/ops/rebuild_search_text and scripts/ops/reindex_media_assets.
//
// Usage:
//
//	media_reindex search-text   --asset-ids a,b --apply
//	media_reindex embeddings    --state ops/jobs/<job>/state.json --dry-run
package main

import (
	"fmt"
	"os"

	"github.com/Marcuss-ops/PipelineGen/scripts/ops/mediareindex"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd, args := os.Args[1], os.Args[2:]
	switch cmd {
	case "search-text":
		os.Exit(mediareindex.RunSearchText(args))
	case "embeddings":
		os.Exit(mediareindex.RunEmbeddings(args))
	case "-h", "--help", "help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "media_reindex: unknown subcommand %q\n", cmd)
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: media_reindex <search-text|embeddings> [flags]")
}
