package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/finaljob"
)

// cmdDiagnoseAsset correlates the four states of a missing final-job asset
// (Producer receipt, Master registry, object store, worker log) from an
// evidence JSON file and prints the responsible component and remedy.
//
// Usage:
//
//	velox diagnose-asset <evidence.json|->
//
// The command is read-only and never touches the job plan.
func cmdDiagnoseAsset(args []string) int {
	fs, err := parseFlags(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "velox diagnose-asset: %v\n", err)
		return exitUsage
	}
	path := fs.get("input", "")
	if path == "" {
		path = fs.get("in", "")
	}
	if path == "" && len(fs.pos) > 0 {
		path = fs.pos[0]
	}
	if strings.TrimSpace(path) == "" {
		fmt.Fprintln(os.Stderr, "velox diagnose-asset: <evidence.json> is required")
		return exitUsage
	}
	var raw []byte
	if path == "-" {
		raw, err = io.ReadAll(os.Stdin)
	} else {
		raw, err = os.ReadFile(path)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "velox diagnose-asset: read evidence: %v\n", err)
		return exitFailure
	}
	var input finaljob.AssetCorrelationInput
	if err := json.Unmarshal(raw, &input); err != nil {
		fmt.Fprintf(os.Stderr, "velox diagnose-asset: decode evidence: %v\n", err)
		return exitUsage
	}
	report := finaljob.DiagnoseFinalJobAsset(input)
	encoded, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "velox diagnose-asset: encode report: %v\n", err)
		return exitFailure
	}
	_, _ = fmt.Fprintln(os.Stdout, string(encoded))
	if report.ResponsibleComponent != "" {
		return exitFailure
	}
	return exitOK
}
