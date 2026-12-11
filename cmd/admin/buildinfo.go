package main

// buildinfo.go — guard against a stale or dirty `bin/admin`.
//
// Ticket 2026-12-11-saucedat-stock/04: the operator repaired 90 stock clips
// with a bin/admin built two commits before the server. The old binary measured
// the first-packet PTS but did not know the `_known` key, so every repair left
// the clip assembly_ready=false while the server computed it correctly. The
// build revision is the only reliable way to tell the two artifacts apart, so
// every invocation says out loud which tree it came from.

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
)

// buildRevision is the VCS identity Go embeds in the binary.
type buildRevision struct {
	Revision string
	Modified bool
	Time     string
	Known    bool
}

// readBuildRevision reads the VCS settings Go stamps into the executable.
func readBuildRevision() buildRevision {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return buildRevision{}
	}
	return buildRevisionFrom(info)
}

// stripRequireClean removes the top-level --require-clean flag from the
// subcommand arguments and reports whether it was present.
func stripRequireClean(args []string) ([]string, bool) {
	filtered := make([]string, 0, len(args))
	found := false
	for _, arg := range args {
		if arg == "--require-clean" {
			found = true
			continue
		}
		filtered = append(filtered, arg)
	}
	return filtered, found
}

// buildRevisionFrom is the pure half so the parsing is testable without a
// rebuilt binary.
func buildRevisionFrom(info *debug.BuildInfo) buildRevision {
	if info == nil {
		return buildRevision{}
	}
	var rev buildRevision
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			rev.Revision = strings.TrimSpace(setting.Value)
		case "vcs.modified":
			rev.Modified = strings.TrimSpace(setting.Value) == "true"
		case "vcs.time":
			rev.Time = strings.TrimSpace(setting.Value)
		}
	}
	rev.Known = rev.Revision != ""
	return rev
}

// enforceBuildRevision warns when the binary cannot prove which commit it was
// built from, and fails when the operator requested a clean build. Emergency
// commands keep working by default: the warning is written to stderr and never
// blocks.
func enforceBuildRevision(requireClean bool) error {
	rev := readBuildRevision()
	switch {
	case !rev.Known:
		message := "binary built without VCS metadata (vcs.revision unknown); it may not match the server or the working tree"
		if requireClean {
			return errors.New("admin: " + message)
		}
		fmt.Fprintf(os.Stderr, "admin: warning: %s — rebuild from the current checkout\n", message)
	case rev.Modified:
		message := fmt.Sprintf("binary built from a dirty tree (vcs.revision=%s, vcs.modified=true); rebuild before trusting its output", rev.Revision)
		if requireClean {
			return errors.New("admin: " + message)
		}
		fmt.Fprintf(os.Stderr, "admin: warning: %s\n", message)
	default:
		if checkoutRevision, err := currentCheckoutRevision(); err == nil && checkoutRevision != "" && checkoutRevision != rev.Revision {
			message := fmt.Sprintf("stale binary: built from vcs.revision=%s, checkout HEAD=%s", rev.Revision, checkoutRevision)
			if requireClean {
				return errors.New("admin: " + message + "; rebuild bin/admin from this checkout")
			}
			fmt.Fprintf(os.Stderr, "admin: warning: %s; rebuild bin/admin from this checkout\n", message)
		}
	}
	return nil
}

// currentCheckoutRevision finds the repository containing the running binary,
// not the caller's arbitrary working directory. This catches a clean but stale
// ./bin/admin as well as a dirty build; without this comparison a perfectly
// clean binary from an old commit looked trustworthy.
func currentCheckoutRevision() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	return checkoutRevisionAt(executable)
}

func checkoutRevisionAt(executable string) (string, error) {
	dir := filepath.Dir(executable)
	for depth := 0; depth < 6; depth++ {
		rootCmd := exec.Command("git", "-C", dir, "rev-parse", "--show-toplevel")
		root, rootErr := rootCmd.Output()
		if rootErr == nil {
			revisionCmd := exec.Command("git", "-C", strings.TrimSpace(string(root)), "rev-parse", "HEAD")
			revision, revisionErr := revisionCmd.Output()
			if revisionErr != nil {
				return "", revisionErr
			}
			return strings.TrimSpace(string(revision)), nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", errors.New("repository containing admin binary not found")
}
