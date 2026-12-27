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
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/proclock"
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
	// idle makes the age test read the newest mtime of the whole subtree
	// instead of the top-level directory. A job workspace keeps its layout for
	// the run's lifetime, so the job directory mtime only moves at start: a
	// long run still writing into output/ would otherwise look stale.
	idle bool
	// skipReason explains why an ENABLED target was disabled for this run
	// (e.g. the unarchived-image protection could not be read). It is copied
	// into the report so an operator sees a deliberate refusal, not a bug.
	skipReason string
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
	// SkipReason explains why an enabled target was not swept in this run: a
	// live job still owns the bytes it would delete.
	SkipReason string `json:"skip_reason,omitempty"`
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
		// The fragment cache is content-addressed and sharded (<2 hex>/<key>), so
		// the age test must read each FILE: a shard directory created long ago
		// would otherwise be deleted wholesale, including fragments a live run
		// still needs (2026-12-09, ticket 05).
		{name: "final-job-fragments", path: filepath.Join(dataDir, "final-job-fragments"), enabled: true, recursive: true},
		// Compiled final_audio masters of past jobs. The Master 51 consumes them
		// through the ObjectStore handoff; the local copy has no reader after the
		// job closes.
		{name: "final-audio", path: filepath.Join(dataDir, "final-audio"), enabled: true},
		// The post-upload safety window: a delivered staged copy is removed
		// immediately, this only collects residues of failed/cancelled jobs.
		{name: "finalize-staging", path: filepath.Join(dataDir, "finalize-staging"), enabled: true, recursive: true},
		// The generic scratch tree. When the pipeline's scratch root resolves to
		// this same directory, the cache subtrees below are delegated: judging
		// them by the directory mtime would delete fresh writes.
		{name: "tmp", path: filepath.Join(dataDir, "tmp"), enabled: true, skip: tmpSkipsFor(tempRoot, filepath.Join(dataDir, "tmp"))},
		// The localized-render work dir (rendered clip + burnt .ass). The
		// render_reuse cache keeps the durable copy; a deleted file is re-rendered
		// or re-materialized on the next job. Files age individually: one throwaway
		// .ass must not pin a 3,6 GB directory.
		{name: "temp-localization", path: filepath.Join(tempRoot, "localization"), enabled: true, recursive: true},
		// The canonical audio-asset materializer scratch (BGM/SFX/entity audio
		// downloaded from Drive and verified by SHA-256 on every cache hit).
		{name: "temp-audioassets", path: filepath.Join(tempRoot, "audioassets"), enabled: true, recursive: true},
		// The shared prepared-asset cache of clip.render and localization. Also
		// content-addressed and SHA-verified, so an old entry only costs a
		// re-materialization.
		{name: "temp-materialized", path: filepath.Join(tempRoot, "materialized"), enabled: true, recursive: true},
		// Per-job worker workspaces (<tempRoot>/pipelinegen/jobs/<job_id>). The
		// worker removes its own directory when the run terminates, and the
		// artifacts are uploaded to the Master before completion, so an entry
		// still here belongs to a crashed or killed attempt. Age is the newest
		// mtime below the entry (see gcTargetSpec.idle); only job_* directories
		// are owned.
		{name: "temp-job-workspaces", path: filepath.Join(tempRoot, "pipelinegen", "jobs"), enabled: true, prefix: "job_", idle: true},
		// Final MP4s downloaded from the Master for post_writer_finalize. They
		// live outside <data> and were never collected (7,5 GB on 2026-12-02).
		// VELOX_GC_VAR_TMP_DIR overrides the location; "-" disables it.
		// skip: la root di staging degli acquisition worker vive qui accanto ma
		// non e' un residuo: Prepare/Release la ricreano per stage ID e una
		// rimozione a job attivi e' stata la causa del 'staging free-space probe
		// failed: no such file or directory' del 2026-12-20 (ticket RJ-02).
		// Difesa in profondita': anche un futuro target non prefix-scoped non
		// dovra' mai toccarla.
		{name: "var-tmp-final", path: varTmpScratchDir(), enabled: varTmpScratchDir() != "", prefix: "pipelinegen-final-",
			skip: map[string]bool{"stock_pipeline_staging": true}},
	}
	// The CAS is a cache of rendered bytes: an old entry may still be the
	// only copy a future run reuses, so deleting it is opt-in. It is also
	// where the durable entity-image library lives — and since ticket 01
	// (2026-12-07) an image is archived to Drive ASYNCHRONOUSLY, so for a while
	// the CAS object is the only copy of bytes that must survive. The sweep
	// therefore skips every content address the media catalog reports as not
	// yet archived, and refuses the whole target when that set cannot be read.
	casTarget := gcTargetSpec{name: "cas", path: filepath.Join(dataDir, "cas"), enabled: fs.has("include-cas"), recursive: true}
	if casTarget.enabled {
		protected, protectErr := protectedCASContentAddresses(fs)
		if protectErr != nil {
			// Fail closed: deleting the only copy of an unarchived image is
			// unrecoverable, so an unreadable protection set disables the
			// sweep instead of guessing.
			casTarget.enabled = false
			casTarget.skipReason = "unarchived-image protection unavailable: " + protectErr.Error()
		} else {
			casTarget.skip = protected
		}
	}
	targets = append(targets, casTarget)

	apply := fs.has("apply")
	// Two concurrent sweeps would both decide a file is reclaimable and then
	// race each other (and a run reading the same fragment cache). The lock is
	// per data directory, so a second `velox gc --apply` refuses instead of
	// pruning the same tree twice.
	if apply {
		sweepLock, lockErr := proclock.Acquire(filepath.Join(dataDir, ".gc.lock"))
		if lockErr != nil {
			if errors.Is(lockErr, proclock.ErrAlreadyRunning) {
				fmt.Fprintf(os.Stderr, "velox gc: another sweep is already pruning %s; %v\n", dataDir, lockErr)
				return exitFailure
			}
			fmt.Fprintf(os.Stderr, "velox gc: cannot take the sweep lock: %v\n", lockErr)
			return exitFailure
		}
		defer func() { _ = sweepLock.Close() }()
	}
	cutoff := time.Now().Add(-olderThan)
	// A worker deletes its workspace when the run terminates, so a workspace
	// whose newest write is inside the retention window belongs to a run that is
	// still non-terminal (or crashed less than the cutoff ago). While one exists,
	// the shared render caches are not collected: a clip downloaded at the start
	// of a long run would otherwise age past the cutoff while the run still needs
	// it. The gate is deliberately blunt — one live run keeps the whole cache —
	// because the cache is shared and no entry names its owning run. The same
	// rule protects data/final-job-fragments: a reused overlay can be older than
	// the cutoff while a live run still references it, and the 2026-12-09
	// incident lost exactly those bytes (ticket 05).
	activeJob := activeJobWorkspace(filepath.Join(tempRoot, "pipelinegen", "jobs"), "job_", cutoff)
	report := gcReport{
		DataDir: dataDir, TempRoot: tempRoot, OlderThan: olderThan.String(),
		Cutoff: cutoff.UTC().Format(time.RFC3339), Applied: apply,
	}
	for _, target := range targets {
		entry := gcTarget{Name: target.name, Path: target.path, Enabled: target.enabled, IncludeByFlag: target.name == "cas", SkipReason: target.skipReason}
		if !target.enabled {
			report.Targets = append(report.Targets, entry)
			continue
		}
		if activeJob != "" && sharedRunScratchTarget(target.name) {
			entry.Enabled = false
			entry.SkipReason = "non-terminal run workspace " + activeJob + " is still being written"
			countGCTree(target.path, &entry)
			report.Targets = append(report.Targets, entry)
			continue
		}
		var sweepErr error
		switch {
		case target.idle:
			sweepErr = sweepGCIdle(target.path, target.prefix, cutoff, apply, &entry)
		case target.recursive:
			sweepErr = sweepGCFiles(target.path, target.prefix, target.skip, cutoff, apply, &entry)
		default:
			sweepErr = sweepGC(target.path, target.prefix, target.skip, cutoff, apply, &entry)
		}
		if err := sweepErr; err != nil {
			report.TotalErrors = append(report.TotalErrors, target.name+": "+err.Error())
		}
		// sweepGCFiles prunes the empty root itself; a finalize that opens
		// <data>/finalize-staging/.staging/.partial afterwards fails with ENOENT
		// ("no such file or directory", ep01 geopolitica 2026-12-24 19:37).
		if apply && sweepErr == nil {
			if _, statErr := os.Stat(target.path); os.IsNotExist(statErr) {
				_ = os.MkdirAll(target.path, 0o755)
			}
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
	// when the calling shell did not load the canonical PipelineGen credential file.
	fmt.Printf("  temp root: %s\n", tempRoot)
	for _, target := range report.Targets {
		if !target.Enabled {
			if target.SkipReason != "" {
				fmt.Printf("  %-20s keep %8.2f GiB in %d %s; not swept: %s\n",
					target.Name, float64(target.KeptBytes)/(1<<30), target.KeptEntries, plural(target.KeptEntries, "file", "files"), target.SkipReason)
				continue
			}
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

// clipCacheTarget names the shared caches that hold clip bytes a live run may
// still read. They are the materialized content-addressed store (render clips)
// and the audio-asset store (analysis clips downloaded from Drive).
// sharedRunScratchTarget reports the targets that a non-terminal run can still
// read: the materialized/audio-asset caches and the final-job fragment cache.
// They are content-addressed and shared between runs, so an entry older than the
// cutoff is not necessarily unreferenced.
func sharedRunScratchTarget(name string) bool {
	return name == "temp-materialized" || name == "temp-audioassets" || name == "final-job-fragments" || name == "finalize-staging"
}

// activeJobWorkspace returns the name of a job workspace whose newest write is
// inside the retention window, or "" when none is live. An unreadable entry
// counts as live (newestModTime returns time.Now() on a walk error), because
// deleting bytes that could not be inspected is worse than a delayed sweep.
func activeJobWorkspace(jobsDir, prefix string, cutoff time.Time) string {
	entries, err := os.ReadDir(jobsDir)
	if err != nil {
		return ""
	}
	now := time.Now()
	for _, entry := range entries {
		if prefix != "" && !strings.HasPrefix(entry.Name(), prefix) {
			continue
		}
		workspace := filepath.Join(jobsDir, entry.Name())
		// A heartbeat marker is authoritative: a dead PID or a stale beat is
		// collected even if some file in the tree is newer. Without a marker
		// the historical mtime rule still applies.
		if live, known := workspaceMarkerLive(workspace, now); known {
			if live {
				return entry.Name()
			}
			continue
		}
		if !newestModTime(workspace).Before(cutoff) {
			return entry.Name()
		}
	}
	return ""
}

// countGCTree fills the "kept" side of a target without deleting anything: the
// report must still say how much the held cache occupies.
func countGCTree(root string, out *gcTarget) {
	_ = filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d == nil || d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		if info, statErr := d.Info(); statErr == nil {
			out.KeptEntries++
			out.KeptBytes += info.Size()
		}
		return nil
	})
}

// tempScratchCacheNames are the scratch-root subtrees with a dedicated target
// instead of riding on the generic tmp sweep: the caches are swept file by
// file, the pipelinegen tree holds the per-job workspaces.
var tempScratchCacheNames = []string{"localization", "audioassets", "materialized", "pipelinegen"}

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
// gcStructuralDirs returns the directory paths that belong to a finalize
// staging root and must survive even when the GC reports zero expired files.
// The stager creates them at construction; deleting them turns a successful
// assembly into ENOENT at publish time (TR-01, 2026-12-27).
func gcStructuralDirs(root string) map[string]bool {
	if filepath.Base(root) != "finalize-staging" {
		return nil
	}
	workspace := filepath.Join(root, ".staging")
	return map[string]bool{
		root:                                 true,
		workspace:                            true,
		filepath.Join(workspace, ".partial"): true,
	}
}

func sweepGCFiles(root, prefix string, protected map[string]bool, cutoff time.Time, apply bool, out *gcTarget) error {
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
		// A protected content address is the only copy of an image whose
		// permanent Drive archive has not completed. The key is the object's
		// file name (the CAS shards by digest prefix, never renames), so the
		// check is exact.
		if protected[d.Name()] {
			if info, statErr := d.Info(); statErr == nil {
				out.KeptEntries++
				out.KeptBytes += info.Size()
			}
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
	structural := gcStructuralDirs(root)
	for _, dir := range dirs {
		if structural[dir] {
			continue // structural staging roots are never GC output (TR-01)
		}
		_ = os.Remove(dir) // only succeeds when empty; that is the point
	}
	return nil
}

// sweepGCIdle removes (or measures) the top-level entries of root that have been
// idle since the cutoff, reading the newest mtime of every file and directory
// below the entry. It is the job-workspace sweep: a worker cleans its directory
// on termination, but a long run keeps writing into the fixed input/work/output
// layout, so the entry's own mtime alone would look stale mid-run.
func sweepGCIdle(root, prefix string, cutoff time.Time, apply bool, out *gcTarget) error {
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, entry := range entries {
		if prefix != "" && !strings.HasPrefix(entry.Name(), prefix) {
			continue
		}
		path := filepath.Join(root, entry.Name())
		size := entrySize(path)
		last := newestModTime(path)
		if !last.Before(cutoff) {
			out.KeptEntries++
			out.KeptBytes += size
			continue
		}
		out.Entries++
		out.ReclaimBytes += size
		if !apply {
			continue
		}
		if err := os.RemoveAll(path); err != nil {
			return fmt.Errorf("remove %s: %w", entry.Name(), err)
		}
	}
	return nil
}

// newestModTime returns the most recent mtime of path and everything below it.
// A walk error returns time.Now(): an entry that could not be fully inspected
// must never look idle, because deleting it would destroy bytes never measured.
func newestModTime(path string) time.Time {
	newest := time.Time{}
	err := filepath.WalkDir(path, func(_ string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.ModTime().After(newest) {
			newest = info.ModTime()
		}
		return nil
	})
	if err != nil {
		return time.Now()
	}
	return newest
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
