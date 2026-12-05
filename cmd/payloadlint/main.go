// Command payloadlint is the offline contract and semantic gate for the
// script.generate job corpus (ops/jobs/**).
//
// It walks a directory, recognises real request envelopes (a JSON object with
// version + items), and applies the SAME strict decoder and semantic checks as
// POST /api/script/generate and velox preflight. Job dumps, poll responses and
// unrelated JSON files are skipped, never reported as malformed payloads.
//
// Exit codes: 0 all envelopes coherent, 1 at least one payload failed,
// 2 usage/IO error.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
)

const (
	exitOK      = 0
	exitFailure = 1
	exitUsage   = 2
)

type payloadIssue struct {
	File     string   `json:"file"`
	Errors   []string `json:"errors,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}

type lintReport struct {
	OK       bool           `json:"ok"`
	Strict   bool           `json:"strict,omitempty"`
	Mode     string         `json:"mode,omitempty"`
	Dir      string         `json:"dir"`
	Checked  int            `json:"checked"`
	Failed   int            `json:"failed"`
	Skipped  int            `json:"skipped"`
	Payloads []payloadIssue `json:"payloads,omitempty"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("payloadlint", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", "ops/jobs", "directory to scan recursively")
	asJSON := fs.Bool("json", false, "emit a machine-readable report")
	strict := fs.Bool("strict", false, "treat semantic warnings as failures")
	mode := fs.String("mode", lintModeDefault, "payload contract to enforce: default | compilation")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if *mode != lintModeDefault && *mode != lintModeCompilation {
		_, _ = fmt.Fprintf(stderr, "payloadlint: unknown mode %q (want %s or %s)\n", *mode, lintModeDefault, lintModeCompilation)
		return exitUsage
	}
	switch fs.NArg() {
	case 0:
	case 1:
		*dir = fs.Arg(0)
	default:
		_, _ = fmt.Fprintln(stderr, "payloadlint: expected at most one directory argument")
		return exitUsage
	}
	report, err := lintDirWithOptions(*dir, *strict, *mode)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "payloadlint: %v\n", err)
		return exitUsage
	}
	if *asJSON {
		encoded, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "payloadlint: %v\n", err)
			return exitUsage
		}
		_, _ = fmt.Fprintln(stdout, string(encoded))
	} else if report.OK {
		_, _ = fmt.Fprintf(stdout, "payloadlint: ok — %d envelope(s) checked in %s (%d non-envelope files skipped)\n", report.Checked, report.Dir, report.Skipped)
		for _, payload := range report.Payloads {
			for _, warning := range payload.Warnings {
				_, _ = fmt.Fprintf(stdout, "  - %s: warning: %s\n", payload.File, warning)
			}
		}
	} else {
		_, _ = fmt.Fprintf(stderr, "payloadlint: FAIL — %d of %d envelope(s) in %s\n", report.Failed, report.Checked, report.Dir)
		for _, payload := range report.Payloads {
			for _, problem := range payload.Errors {
				_, _ = fmt.Fprintf(stderr, "  - %s: %s\n", payload.File, problem)
			}
			for _, warning := range payload.Warnings {
				_, _ = fmt.Fprintf(stderr, "  - %s: warning: %s\n", payload.File, warning)
			}
		}
	}
	if report.OK {
		return exitOK
	}
	return exitFailure
}
