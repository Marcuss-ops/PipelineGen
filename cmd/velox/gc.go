package main

// gc.go — reclaim the disk the pipeline accumulates.
//
// Why (2026-11-23): the host was at 98% (7 GB free) with 5,0 GB of
// final-job-fragments, 4,6 GB of tmp and 5,5 GB of cas. Every run needs room
// for the fragments it assembles plus the returned MP4, so a full volume fails
// late and opaquely. Nothing here touches the media catalog, the job ledger or
// the SQLite stores: only regenerable scratch directories.
//
// Dry-run by default: an operator reads the reclaimable total first, then
// re-runs with --apply. Entries newer than the cutoff are never touched,
// because a running job may still own them.

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// gcTargetSpec is one scratch location. prefix narrows a shared directory to
// the files this pipeline owns.
type gcTargetSpec struct {
	name    string
	path    string
	enabled bool
	prefix  string
	// recursive sweeps individual FILES (content-addressed staging has a
	// sharded <2 hex>/<key> layout, so a top-level-only walk would only see a
	// recently created shard directory and keep every old object).
	recursive bool
	// skip names top-level entries delegated to a dedicated target. A
	// whole-directory age test reads the DIRECTORY mtime, which only moves when
	// an entry is added or removed: an old cache directory still receiving
	// writes into existing files would be deleted wholesale. Only set when the
	// delegated target resolves to the same path.
	skip map[string]bool
}

type gcTarget struct {
	Name          string `json:"name"`
	Path          string `json:"path"`
	Entries       int    `json:"entries"`
	ReclaimBytes  int64  `json:"reclaim_bytes"`
	KeptEntries   int    `json:"kept_entries"`
	KeptBytes     int64  `json:"kept_bytes"`
	Enabled       bool   `json:"enabled"`
	IncludeByFlag bool   `json:"include_by_flag,omitempty"`
}

type gcReport struct {
	DataDir     string     `json:"data_dir"`
	TempRoot    string     `json:"temp_root"`
	OlderThan   string     `json:"older_than"`
	Cutoff      string     `json:"cutoff"`
	Applied     bool       `json:"applied"`
	Targets     []gcTarget `json:"targets"`
	TotalBytes  int64      `json:"total_bytes"`
	TotalFree   uint64     `json:"total_free_bytes"`
	TotalErrors []string   `json:"errors,omitempty"`
}

func cmdGC(args []string) int {
	fs, err := parseFlags(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "velox gc: %v\n", err)
		return exitUsage
	}
	// 24h is the canonical scratch retention: every target below is regenerable
	// and a job never needs yesterday's fragment. The historical 168h let ~17 GB
	// of scratch accumulate (2026-12-02).
	olderThan, err := time.ParseDuration(fs.get("older-than", "24h"))
	if err != nil || olderThan <= 0 {
		fmt.Fprintf(os.Stderr, "velox gc: invalid --older-than %q (use a duration like 24h)\n", fs.get("older-than", ""))
		return exitUsage
	}
	dataDir := strings.TrimSpace(fs.get("data-dir", ""))
	if dataDir == "" {
		dataDir = defaultPreflightDataDir()
	}
	info, statErr := os.Stat(dataDir)
	if statErr != nil || !info.IsDir() {
		fmt.Fprintf(os.Stderr, "velox gc: data dir not found: %s\n", dataDir)
		return exitFailure
	}

	// The pipeline's configured scratch root (config storage.temp_dir, shipped
	// as VELOX_TEMP_DIR). Its cache subdirectories are regenerable but large:
	// on 2026-12-05 they held 6,14 GiB that no target collected because the
	// only var-tmp target is prefix-scoped to pipelinegen-final-.
	tempRoot := tempScratchRoot(dataDir)

	targets := []gcTargetSpec{
		{"final-job-fragments", filepath.Join(dataDir, "final-job-fragments"), true, "", false, nil},
		// Compiled final_audio masters of past jobs. The Master 51 consumes them
		// through the ObjectStore handoff; the local copy has no reader after the
		// job closes.
		{"final-audio", filepath.Join(dataDir, "final-audio"), true, "", false, nil},
		// The post-upload safety window: a delivered staged copy is removed
		// immediately, this only collects residues of failed/cancelled jobs.
		{"finalize-staging", filepath.Join(dataDir, "finalize-staging"), true, "", true, nil},
		// The generic scratch tree. When the pipeline's scratch root resolves to
		// this same directory, the cache subtrees below are delegated: judging
		// them by the directory mtime would delete fresh writes.
		{"tmp", filepath.Join(dataDir, "tmp"), true, "", false, tmpSkipsFor(tempRoot, filepath.Join(dataDir, "tmp"))},
		// The localized-render work dir (rendered clip + burnt .ass). The
		// render_reuse cache keeps the durable copy; a deleted file is re-rendered
		// or re-materialized on the next job. Files age individually: one throwaway
		// .ass must not pin a 3,6 GB directory.
		{"temp-localization", filepath.Join(tempRoot, "localization"), true, "", true, nil},
		// The canonical audio-asset materializer scratch (BGM/SFX/entity audio
		// downloaded from Drive and verified by SHA-256 on every cache hit).
		{"temp-audioassets", filepath.Join(tempRoot, "audioassets"), true, "", true, nil},
		// The shared prepared-asset cache of clip.render and localization. Also
		// content-addressed and SHA-verified, so an old entry only costs a
		// re-materialization.
		{"temp-materialized", filepath.Join(tempRoot, "materialized"), true, "", true, nil},
		// Final MP4s downloaded from the Master for post_writer_finalize. They
		// live outside <data> and were never collected (7,5 GB on 2026-12-02).
		// VELOX_GC_VAR_TMP_DIR overrides the location; "-" disables it.
		{"var-tmp-final", varTmpScratchDir(), varTmpScratchDir() != "", "pipelinegen-final-", false, nil},
		// The CAS is a cache of rendered bytes: an old entry may still be the
		// only copy a future run reuses, so deleting it is opt-in. It is also
		// where the durable entity-image cache lives.
		{"cas", filepath.Join(dataDir, "cas"), fs.has("include-cas"), "", false, nil},
	}

	cutoff := time.Now().Add(-olderThan)
	apply := fs.has("apply")
	report := gcReport{
		DataDir: dataDir, TempRoot: tempRoot, OlderThan: olderThan.String(),
		Cutoff: cutoff.UTC().Format(time.RFC3339), Applied: apply,
	}
	for _, target := range targets {
		entry := gcTarget{Name: target.name, Path: target.path, Enabled: target.enabled, IncludeByFlag: target.name == "cas"}
		if !target.enabled {
			report.Targets = append(report.Targets, entry)
			continue
		}
		sweep := sweepGC
		if target.recursive {
			sweep = sweepGCFiles
		}
		if err := sweep(target.path, target.prefix, target.skip, cutoff, apply, &entry); err != nil {
			report.TotalErrors = append(report.TotalErrors, target.name+": "+err.Error())
		}
		report.TotalBytes += entry.ReclaimBytes
		report.Targets = append(report.Targets, entry)
	}
	report.TotalFree = checkDisk(dataDir, 0).FreeBytes

	if fs.has("json") {
		return emitJSON(report)
	}
	mode := "dry-run"
	if apply {
		mode = "APPLIED"
	}
	fmt.Printf("velox gc (%s) — %s, older than %s (cutoff %s)\n", mode, dataDir, olderThan, report.Cutoff)
	// The cache targets live under storage.temp_dir (VELOX_TEMP_DIR). Printing
	// it makes a "0 entries" cache line explainable instead of looking broken
	// when the calling shell did not load /etc/pipelinegen/pipelinegen.env.
	fmt.Printf("  temp root: %s\n", tempRoot)
	for _, target := range report.Targets {
		if !target.Enabled {
			reason := "disabled"
			if target.IncludeByFlag {
				reason = "--include-cas"
			}
			fmt.Printf("  %-20s skipped (%s)\n", target.Name, reason)
			continue
		}
		fmt.Printf("  %-20s reclaim %8.2f GiB in %d entr%s; keep %8.2f GiB in %d entr%s\n",
			target.Name,
			float64(target.ReclaimBytes)/(1<<30), target.Entries, plural(target.Entries, "y", "ies"),
			float64(target.KeptBytes)/(1<<30), target.KeptEntries, plural(target.KeptEntries, "y", "ies"))
	}
	fmt.Printf("  total reclaimable: %.2f GiB\n", float64(report.TotalBytes)/(1<<30))
	if !apply && report.TotalBytes > 0 {
		fmt.Println("  re-run with --apply to delete")
	}
	for _, problem := range report.TotalErrors {
		fmt.Fprintf(os.Stderr, "  warn: %s\n", problem)
	}
	if len(report.TotalErrors) > 0 && apply {
		return exitFailure
	}
	return exitOK
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// tempScratchCacheNames are the cache subtrees of the scratch root that have a
// dedicated file-level target instead of riding on the generic tmp sweep.
var tempScratchCacheNames = []string{"localization", "audioassets", "materialized"}

// tempScratchRoot resolves config storage.temp_dir the way the service does:
// VELOX_TEMP_DIR when set (absolute wins, relative joins the data dir),
// otherwise <data>/tmp, which is also the generic tmp target.
func tempScratchRoot(dataDir string) string {
	if raw := strings.TrimSpace(os.Getenv("VELOX_TEMP_DIR")); raw != "" {
		if filepath.IsAbs(raw) {
			return filepath.Clean(raw)
		}
		return filepath.Join(dataDir, raw)
	}
	return filepath.Join(dataDir, "tmp")
}

// tmpSkipsFor returns the cache subtrees the generic tmp sweep must leave to
// their dedicated targets. Empty when the scratch root is a different tree.
func tmpSkipsFor(tempRoot, tmpDir string) map[string]bool {
	absTemp, errTemp := filepath.Abs(tempRoot)
	absTmp, errTmp := filepath.Abs(tmpDir)
	if errTemp != nil || errTmp != nil || absTemp != absTmp {
		return nil
	}
	skip := make(map[string]bool, len(tempScratchCacheNames))
	for _, name := range tempScratchCacheNames {
		skip[name] = true
	}
	return skip
}

// varTmpScratchDir resolves the shared /var/tmp scratch root. The sweep is
// skipped entirely when explicitly disabled, so a test or a host without that
// tree never touches a shared directory.
func varTmpScratchDir() string {
	if raw, ok := os.LookupEnv("VELOX_GC_VAR_TMP_DIR"); ok {
		raw = strings.TrimSpace(raw)
		if raw == "-" || raw == "" {
			return ""
		}
		return raw
	}
	return "/var/tmp/pipelinegen"
}

// sweepGCFiles removes (or measures) individual files below root whose
// modification time is older than the cutoff, then prunes the empty
// directories it leaves behind. Used by sharded content-addressed staging,
// where a whole-directory age test would be dominated by a freshly created
// shard directory.
func sweepGCFiles(root, prefix string, _ map[string]bool, cutoff time.Time, apply bool, out *gcTarget) error {
	var dirs []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if os.IsNotExist(walkErr) {
				return nil
			}
			return walkErr
		}
		if d.IsDir() {
			dirs = append(dirs, path)
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if prefix != "" && !strings.HasPrefix(d.Name(), prefix) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if !info.ModTime().Before(cutoff) {
			out.KeptEntries++
			out.KeptBytes += info.Size()
			return nil
		}
		out.Entries++
		out.ReclaimBytes += info.Size()
		if !apply {
			return nil
		}
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove %s: %w", path, err)
		}
		return nil
	})
	if err != nil || !apply {
		return err
	}
	// Deepest first, so a parent becomes empty only after its children.
	sort.Sort(sort.Reverse(sort.StringSlice(dirs)))
	for _, dir := range dirs {
		_ = os.Remove(dir) // only succeeds when empty; that is the point
	}
	return nil
}

// sweepGC removes (or measures) the entries of one scratch directory whose
// modification time is older than the cutoff. Only top-level entries are
// considered: a fragment directory is owned as a whole, so a partially-written
// job is either old (safe) or new (kept).
func sweepGC(root, prefix string, skip map[string]bool, cutoff time.Time, apply bool, out *gcTarget) error {
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, entry := range entries {
		// A prefix-scoped target owns only files it named (the /var/tmp
		// directory is shared with other tools).
		if prefix != "" && !strings.HasPrefix(entry.Name(), prefix) {
			continue
		}
		// A delegated subtree is measured and collected file by file by its own
		// target; judging it by the directory mtime would delete fresh writes.
		if skip[entry.Name()] {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		size := entrySize(filepath.Join(root, entry.Name()))
		if info.ModTime().After(cutoff) {
			out.KeptEntries++
			out.KeptBytes += size
			continue
		}
		out.Entries++
		out.ReclaimBytes += size
		if !apply {
			continue
		}
		if err := os.RemoveAll(filepath.Join(root, entry.Name())); err != nil {
			return fmt.Errorf("remove %s: %w", entry.Name(), err)
		}
	}
	return nil
}

// entrySize sums the regular files below path. Symlinks are not followed: a
// link inside the scratch tree must never make the sweep report or delete
// something outside it.
func entrySize(path string) int64 {
	var total int64
	_ = filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d == nil || d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		if info, statErr := d.Info(); statErr == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}
