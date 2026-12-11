// cmd/admin/main.go — admin CLI entry point
//
// Pure composition delegator: parse argv, route to dispatchSubcommand
// (in cmd/admin/subcommands.go), and surface the result to the
// operator. All subcommand implementations, the canonical command
// list, the dispatch switch, and the usage block live in
// cmd/admin/subcommands.go; the cmd-context helper lives in
// cmd/admin/flags.go.

package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/doctor"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/runtimeenv"
)

func main() {
	// Load the host environment BEFORE any subcommand resolves config or
	// opens the database (ticket belen-stefano-postmortem/10). Explicit shell
	// variables still win; a broken file fails with a readable message.
	if _, err := runtimeenv.Load(runtimeenv.Path()); err != nil {
		fmt.Fprintf(os.Stderr, "admin: %v\n", err)
		os.Exit(2)
	}
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	name := os.Args[1]
	args := os.Args[2:]

	// --require-clean is a top-level flag: it is consumed here, never passed
	// to a subcommand's own flag parser.
	requireClean := false
	if filtered, ok := stripRequireClean(args); ok {
		requireClean = true
		args = filtered
	}
	if err := enforceBuildRevision(requireClean); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	err := dispatchSubcommand(name, args)
	if err != nil {
		// `admin doctor` reports an incomplete environment with exit 2, the
		// canonical "prerequisites missing" code, so a wrapper can tell it
		// apart from a command failure (exit 1).
		if errors.Is(err, doctor.ErrPrerequisites) {
			os.Exit(2)
		}
		if errors.Is(err, errUnknownCommand) {
			fmt.Printf("Unknown command: %s\n\n", name)
			printUsage()
		} else {
			fmt.Fprintf(os.Stderr, "Error running command %s: %v\n", name, err)
		}
		os.Exit(1)
	}
}
