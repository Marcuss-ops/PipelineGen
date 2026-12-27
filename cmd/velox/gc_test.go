package main

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/proclock"
)

func writeAgedFile(t *testing.T, path string, modTime time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("scratch"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, modTime, modTime); err != nil {
		t.Fatal(err)
	}
}

// ageTree stamps every file and directory below root, so a fixture looks like a
// run that stopped at modTime instead of carrying the test's creation times.
func ageTree(t *testing.T, root string, modTime time.Time) {
	t.Helper()
	var paths []string
	if err := filepath.WalkDir(root, func(path string, _ os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		paths = append(paths, path)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		if err := os.Chtimes(path, modTime, modTime); err != nil {
			t.Fatal(err)
		}
	}
}

// TestCmdGCCleansEphemeralScratchOnly is Ticket 06's GC contract: every
// ephemeral directory is collected at 24h, while the durable CAS tree (entity
// images) and files younger than the cutoff are untouched.
func TestCmdGCCleansEphemeralScratchOnly(t *testing.T) {
	// Never let a test sweep the real shared /var/tmp tree.
	t.Setenv("VELOX_GC_VAR_TMP_DIR", "-")
	dataDir := t.TempDir()
	old := time.Now().Add(-48 * time.Hour)
	fresh := time.Now().Add(-time.Hour)

	fragments := filepath.Join(dataDir, "final-job-fragments", "job-1")
	audio := filepath.Join(dataDir, "final-audio", "job-1.m4a")
	staging := filepath.Join(dataDir, "finalize-staging", "objects", "aa", "abc")
	tmp := filepath.Join(dataDir, "tmp", "old.tmp")
	cas := filepath.Join(dataDir, "cas", "ab", "abcdef")
	young := filepath.Join(dataDir, "tmp", "young.tmp")
	for _, path := range []string{fragments, audio, staging, tmp, cas} {
		writeAgedFile(t, path, old)
	}
	writeAgedFile(t, young, fresh)

	if code := cmdGC([]string{"--data-dir", dataDir, "--older-than", "24h", "--apply"}); code != exitOK {
		t.Fatalf("cmdGC exit = %d, want %d", code, exitOK)
	}
	for name, path := range map[string]string{
		"final-job-fragments": fragments,
		"final-audio":         audio,
		"finalize-staging":    staging,
		"tmp":                 tmp,
	} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s: %s must have been collected (stat err=%v)", name, path, err)
		}
	}
	if _, err := os.Stat(cas); err != nil {
		t.Errorf("the CAS tree must be untouched without --include-cas: %v", err)
	}
	if _, err := os.Stat(young); err != nil {
		t.Errorf("a file younger than the cutoff must be kept: %v", err)
	}
}

// TestSweepGCDoesNotTouchUnprefixedFiles pins the /var/tmp scoping: the shared
// directory is only swept for files this pipeline named.
// TestCmdGCCleansConfiguredTempCaches pins the 2026-12-05 target extension: the
// localization, audioassets and materialized caches of storage.temp_dir are
// collected file by file at the same 24h cutoff, and a fresh file survives
// inside an otherwise old cache directory.
func TestCmdGCCleansConfiguredTempCaches(t *testing.T) {
	t.Setenv("VELOX_GC_VAR_TMP_DIR", "-")
	tempRoot := t.TempDir()
	t.Setenv("VELOX_TEMP_DIR", tempRoot)
	dataDir := t.TempDir()
	old := time.Now().Add(-48 * time.Hour)
	fresh := time.Now().Add(-time.Hour)

	oldLocalized := filepath.Join(tempRoot, "localization", "yt_a_1_5_v1.it.mp4")
	oldAudio := filepath.Join(tempRoot, "audioassets", "assets", "yt_b_1_5_v1.mp4")
	oldMaterialized := filepath.Join(tempRoot, "materialized", "assets", "ab12", "source.mp4")
	freshMaterialized := filepath.Join(tempRoot, "materialized", "assets", "cd34", "source.mp4")
	for _, path := range []string{oldLocalized, oldAudio, oldMaterialized} {
		writeAgedFile(t, path, old)
	}
	writeAgedFile(t, freshMaterialized, fresh)

	if code := cmdGC([]string{"--data-dir", dataDir, "--older-than", "24h", "--apply"}); code != exitOK {
		t.Fatalf("cmdGC exit = %d, want %d", code, exitOK)
	}
	for name, path := range map[string]string{
		"localization": oldLocalized,
		"audioassets":  oldAudio,
		"materialized": oldMaterialized,
	} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s: %s must have been collected (stat err=%v)", name, path, err)
		}
	}
	if _, err := os.Stat(freshMaterialized); err != nil {
		t.Errorf("a cache file younger than the cutoff must be kept: %v", err)
	}
}

// Ticket 02 criterion 4: a clip downloaded at the start of a long run must not
// age past the cutoff while the run still needs it. A live job workspace (the
// worker deletes it on termination) holds the whole shared clip cache; once the
// workspace is idle, the normal 24h sweep resumes.
func TestCmdGCHoldsClipCacheWhileAJobWorkspaceIsLive(t *testing.T) {
	t.Setenv("VELOX_GC_VAR_TMP_DIR", "-")
	tempRoot := t.TempDir()
	t.Setenv("VELOX_TEMP_DIR", tempRoot)
	dataDir := t.TempDir()
	old := time.Now().Add(-48 * time.Hour)

	materialized := filepath.Join(tempRoot, "materialized", "assets", "ab12", "source.mp4")
	audioAsset := filepath.Join(tempRoot, "audioassets", "assets", "song.mp3")
	writeAgedFile(t, materialized, old)
	writeAgedFile(t, audioAsset, old)
	liveWorkspace := filepath.Join(tempRoot, "pipelinegen", "jobs", "job_live", "input", "clip.mp4")
	writeAgedFile(t, liveWorkspace, time.Now().Add(-time.Minute))

	if code := cmdGC([]string{"--data-dir", dataDir, "--older-than", "24h", "--apply"}); code != exitOK {
		t.Fatalf("cmdGC exit = %d, want %d", code, exitOK)
	}
	for name, path := range map[string]string{"materialized": materialized, "audioassets": audioAsset} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s must be kept while a job workspace is live: %v", name, err)
		}
	}

	// The run ended (the worker would have removed the directory): its workspace
	// is now idle, so the clips are no longer referenced and get collected.
	ageTree(t, filepath.Join(tempRoot, "pipelinegen", "jobs", "job_live"), old)
	if code := cmdGC([]string{"--data-dir", dataDir, "--older-than", "24h", "--apply"}); code != exitOK {
		t.Fatalf("second cmdGC exit = %d, want %d", code, exitOK)
	}
	for name, path := range map[string]string{"materialized": materialized, "audioassets": audioAsset} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s must be collected once no run is live (stat err=%v)", name, err)
		}
	}
}

// Ticket 05 criterion: a final-job fragment (a reused overlay, for instance) can
// be older than the retention cutoff while a live run still references it. The
// sweep must keep the fragment cache for the whole lifetime of the run, because
// the 2026-12-09 incident lost a cached overlay whose Objectstore copy had
// already been swept: the job died with `asset not found` after the voiceover.
func TestCmdGCHoldsFinalJobFragmentsWhileAJobWorkspaceIsLive(t *testing.T) {
	t.Setenv("VELOX_GC_VAR_TMP_DIR", "-")
	tempRoot := t.TempDir()
	t.Setenv("VELOX_TEMP_DIR", tempRoot)
	dataDir := t.TempDir()
	old := time.Now().Add(-48 * time.Hour)

	fragment := filepath.Join(dataDir, "final-job-fragments", "a8", "bdb8f17d.mp4")
	writeAgedFile(t, fragment, old)
	liveWorkspace := filepath.Join(tempRoot, "pipelinegen", "jobs", "job_live", "input", "clip.mp4")
	writeAgedFile(t, liveWorkspace, time.Now().Add(-time.Minute))

	if code := cmdGC([]string{"--data-dir", dataDir, "--older-than", "24h", "--apply"}); code != exitOK {
		t.Fatalf("cmdGC exit = %d, want %d", code, exitOK)
	}
	if _, err := os.Stat(fragment); err != nil {
		t.Fatalf("final-job fragment must be kept while a job workspace is live: %v", err)
	}

	ageTree(t, filepath.Join(tempRoot, "pipelinegen", "jobs", "job_live"), old)
	if code := cmdGC([]string{"--data-dir", dataDir, "--older-than", "24h", "--apply"}); code != exitOK {
		t.Fatalf("second cmdGC exit = %d, want %d", code, exitOK)
	}
	if _, err := os.Stat(fragment); !os.IsNotExist(err) {
		t.Fatalf("fragment must be collected once no run is live (stat err=%v)", err)
	}
}

// A second concurrent `--apply` must refuse rather than prune the same tree: two
// sweeps can both classify a file as reclaimable while a run is reading it, and
// the losing sweep then deletes bytes the winner is still publishing.
func TestCmdGCRefusesAConcurrentSweep(t *testing.T) {
	t.Setenv("VELOX_GC_VAR_TMP_DIR", "-")
	dataDir := t.TempDir()
	old := time.Now().Add(-48 * time.Hour)
	fragment := filepath.Join(dataDir, "final-job-fragments", "a8", "overlay.mp4")
	writeAgedFile(t, fragment, old)

	held, err := proclock.Acquire(filepath.Join(dataDir, ".gc.lock"))
	if err != nil {
		t.Fatalf("hold sweep lock: %v", err)
	}
	if code := cmdGC([]string{"--data-dir", dataDir, "--older-than", "24h", "--apply"}); code != exitFailure {
		t.Fatalf("cmdGC exit = %d, want %d while another sweep holds the lock", code, exitFailure)
	}
	if _, err := os.Stat(fragment); err != nil {
		t.Errorf("a refused sweep must not delete anything: %v", err)
	}
	if err := held.Close(); err != nil {
		t.Fatalf("release sweep lock: %v", err)
	}
	if code := cmdGC([]string{"--data-dir", dataDir, "--older-than", "24h", "--apply"}); code != exitOK {
		t.Fatalf("cmdGC after release exit = %d, want %d", code, exitOK)
	}
	if _, err := os.Stat(fragment); !os.IsNotExist(err) {
		t.Fatalf("the released sweep must collect the old fragment (stat err=%v)", err)
	}
}

// TestCmdGCDelegatesCachesNestedUnderTmp is the data-loss guard for a default
// layout, where storage.temp_dir is <data>/tmp. The generic tmp sweep judges a
// directory by its own mtime, which does not move when a running job writes into
// an existing file: without delegation it would delete a whole cache subtree
// that still holds fresh bytes.
func TestCmdGCDelegatesCachesNestedUnderTmp(t *testing.T) {
	t.Setenv("VELOX_GC_VAR_TMP_DIR", "-")
	t.Setenv("VELOX_TEMP_DIR", "")
	dataDir := t.TempDir()
	cacheDir := filepath.Join(dataDir, "tmp", "localization")
	fresh := filepath.Join(cacheDir, "fresh.mp4")
	oldFile := filepath.Join(cacheDir, "old.mp4")
	writeAgedFile(t, fresh, time.Now().Add(-time.Hour))
	writeAgedFile(t, oldFile, time.Now().Add(-48*time.Hour))
	// An old directory mtime with a fresh file inside is exactly the case the
	// whole-directory sweep cannot see.
	if err := os.Chtimes(cacheDir, time.Now().Add(-48*time.Hour), time.Now().Add(-48*time.Hour)); err != nil {
		t.Fatal(err)
	}

	if code := cmdGC([]string{"--data-dir", dataDir, "--older-than", "24h", "--apply"}); code != exitOK {
		t.Fatalf("cmdGC exit = %d, want %d", code, exitOK)
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Errorf("the tmp sweep must not delete a cache subtree with fresh files: %v", err)
	}
	if _, err := os.Stat(oldFile); !os.IsNotExist(err) {
		t.Errorf("the delegated target must still collect the old file (stat err=%v)", err)
	}

	// The same delegation covers the per-job workspaces: the generic tmp sweep
	// must leave pipelinegen/ to the idle-workspace target instead of judging it
	// by the directory mtime.
	jobDir := filepath.Join(dataDir, "tmp", "pipelinegen", "jobs", "job_old")
	jobFile := filepath.Join(jobDir, "output", "script.json")
	writeAgedFile(t, jobFile, time.Now().Add(-48*time.Hour))
	ageTree(t, jobDir, time.Now().Add(-48*time.Hour))
	if _, err := os.Stat(jobFile); err != nil {
		t.Fatalf("fixture: %v", err)
	}
	if err := cmdGC([]string{"--data-dir", dataDir, "--older-than", "24h", "--apply"}); err != exitOK {
		t.Fatalf("second cmdGC exit = %d, want %d", err, exitOK)
	}
	if _, err := os.Stat(jobDir); !os.IsNotExist(err) {
		t.Errorf("the job-workspace target must collect the idle job under tmp/pipelinegen (stat err=%v)", err)
	}
}

// TestCmdGCCleansIdleJobWorkspaces pins the job-workspace target: a worker
// deletes its own directory when a run terminates, so what remains is a crashed
// or killed attempt. The age test is the newest mtime in the subtree, because a
// long run writes into output/ without moving the job directory's own mtime.
func TestCmdGCCleansIdleJobWorkspaces(t *testing.T) {
	t.Setenv("VELOX_GC_VAR_TMP_DIR", "-")
	tempRoot := t.TempDir()
	t.Setenv("VELOX_TEMP_DIR", tempRoot)
	dataDir := t.TempDir()
	old := time.Now().Add(-48 * time.Hour)
	fresh := time.Now().Add(-time.Hour)

	jobsRoot := filepath.Join(tempRoot, "pipelinegen", "jobs")
	idle := filepath.Join(jobsRoot, "job_idle", "output", "final_audio.m4a")
	active := filepath.Join(jobsRoot, "job_active", "output", "script.json")
	slow := filepath.Join(jobsRoot, "job_slow", "output", "script.json")
	foreign := filepath.Join(jobsRoot, "notes.txt")
	writeAgedFile(t, idle, old)
	ageTree(t, filepath.Join(jobsRoot, "job_idle"), old)
	writeAgedFile(t, active, fresh)
	writeAgedFile(t, foreign, old)
	// The job started long ago (directories are old) and is still writing into
	// the existing output/ directory: it must survive.
	writeAgedFile(t, slow, old)
	ageTree(t, filepath.Join(jobsRoot, "job_slow"), old)
	writeAgedFile(t, slow, fresh)

	if code := cmdGC([]string{"--data-dir", dataDir, "--older-than", "24h", "--apply"}); code != exitOK {
		t.Fatalf("cmdGC exit = %d, want %d", code, exitOK)
	}
	if _, err := os.Stat(filepath.Dir(filepath.Dir(idle))); !os.IsNotExist(err) {
		t.Errorf("an idle job workspace must have been collected (stat err=%v)", err)
	}
	for name, path := range map[string]string{
		"active job":       active,
		"long job":         slow,
		"unprefixed entry": foreign,
	} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s must be kept: %v", name, err)
		}
	}
}

func TestSweepGCDoesNotTouchUnprefixedFiles(t *testing.T) {
	root := t.TempDir()
	old := time.Now().Add(-48 * time.Hour)
	owned := filepath.Join(root, "pipelinegen-final-job.mp4")
	foreign := filepath.Join(root, "someone-elses-file.txt")
	writeAgedFile(t, owned, old)
	writeAgedFile(t, foreign, old)

	var entry gcTarget
	if err := sweepGC(root, "pipelinegen-final-", nil, time.Now().Add(-24*time.Hour), true, &entry); err != nil {
		t.Fatalf("sweepGC: %v", err)
	}
	if _, err := os.Stat(owned); !os.IsNotExist(err) {
		t.Fatalf("the pipeline-owned file must be removed (stat err=%v)", err)
	}
	if _, err := os.Stat(foreign); err != nil {
		t.Fatalf("an unprefixed file must be kept: %v", err)
	}
}

// TestSweepGCFilesKeepsProtectedContentAddresses pins the unarchived-image gate
// of ticket 01: a CAS object whose content address still has no permanent Drive
// copy is held back even when the sweep is allowed to delete by age, while an
// ordinary old object is collected.
func TestSweepGCFilesKeepsProtectedContentAddresses(t *testing.T) {
	root := t.TempDir()
	old := time.Now().Add(-48 * time.Hour)
	protectedHash := "2c5be396a34aa6559d2a9a3c9d1e6fe7f0f8b7e6d5c4b3a29180716253443526"
	otherHash := "9f1d5b9650d5d8c7b1f2a3e4d5c6b7a8990112233445566778899aabbccddeef"
	protectedPath := filepath.Join(root, protectedHash[0:2], protectedHash[2:4], protectedHash)
	otherPath := filepath.Join(root, otherHash[0:2], otherHash[2:4], otherHash)
	writeAgedFile(t, protectedPath, old)
	writeAgedFile(t, otherPath, old)

	var entry gcTarget
	if err := sweepGCFiles(root, "", map[string]bool{protectedHash: true}, time.Now().Add(-24*time.Hour), true, &entry); err != nil {
		t.Fatalf("sweepGCFiles: %v", err)
	}
	if _, err := os.Stat(protectedPath); err != nil {
		t.Fatalf("an unarchived image must survive the CAS sweep: %v", err)
	}
	if _, err := os.Stat(otherPath); !os.IsNotExist(err) {
		t.Fatalf("an unprotected old object must be collected (stat err=%v)", err)
	}
	if entry.KeptEntries != 1 || entry.Entries != 1 {
		t.Fatalf("report = kept %d / reclaimed %d, want 1 / 1", entry.KeptEntries, entry.Entries)
	}
}

// TestCmdGCRefusesToSweepCASWithoutArchiveProtection is the fail-closed half of
// the same requirement: when the media catalog cannot be reached, `--include-cas`
// must not delete anything, because the sweep cannot tell an unarchived image
// from scratch. A redundant 24h delay is recoverable; deleted originals are not.
func TestCmdGCRefusesToSweepCASWithoutArchiveProtection(t *testing.T) {
	t.Setenv("VELOX_GC_VAR_TMP_DIR", "-")
	t.Setenv(gcProtectionDSNEnv, "")
	dataDir := t.TempDir()
	old := time.Now().Add(-48 * time.Hour)
	hash := "2c5be396a34aa6559d2a9a3c9d1e6fe7f0f8b7e6d5c4b3a29180716253443526"
	object := filepath.Join(dataDir, "cas", hash[0:2], hash[2:4], hash)
	writeAgedFile(t, object, old)

	if code := cmdGC([]string{"--data-dir", dataDir, "--older-than", "24h", "--include-cas", "--apply"}); code != exitOK {
		t.Fatalf("cmdGC exit = %d, want %d (a refused target is a reported skip, not a failure)", code, exitOK)
	}
	if _, err := os.Stat(object); err != nil {
		t.Fatalf("the CAS must not be swept when archive protection is unavailable: %v", err)
	}
}

// TR-01: the finalize-staging root and its two structural children must
// survive a recursive sweep even when no expired file was collected.
func TestTrilogyStagingRoots(t *testing.T) {
	root := filepath.Join(t.TempDir(), "finalize-staging")
	ws := filepath.Join(root, ".staging")
	partial := filepath.Join(ws, ".partial")
	if err := os.MkdirAll(partial, 0o700); err != nil {
		t.Fatal(err)
	}
	var report gcTarget
	if err := sweepGCFiles(root, "", nil, time.Now().Add(-24*time.Hour), true, &report); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{root, ws, partial} {
		if _, err := os.Stat(dir); err != nil {
			t.Errorf("structural staging dir removed: %s: %v", dir, err)
		}
	}
	if report.Entries != 0 {
		t.Fatalf("empty sweep reported entries=%d, want 0", report.Entries)
	}
}

// P77-02: a concurrent Stage must not lose its structural directories when a
// GC sweep happens to run in the same window. The stager recreates a missing
// .partial, but it never recreates the workspace root once the sweep has
// removed it; this test pins the two sides against that race.
func TestTrilogyStagingRootsSurviveConcurrentSweep(t *testing.T) {
	t.Setenv("VELOX_GC_VAR_TMP_DIR", "-")
	root := filepath.Join(t.TempDir(), "finalize-staging")
	workspace := filepath.Join(root, ".staging")
	partial := filepath.Join(workspace, ".partial")
	if err := os.MkdirAll(partial, 0o700); err != nil {
		t.Fatal(err)
	}
	ageTree(t, root, time.Now().Add(-48*time.Hour))

	var wg sync.WaitGroup
	errCh := make(chan error, 32)
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			var report gcTarget
			if err := sweepGCFiles(root, "", nil, time.Now().Add(-24*time.Hour), true, &report); err != nil {
				errCh <- err
			}
		}()
		go func() {
			defer wg.Done()
			if err := os.MkdirAll(partial, 0o700); err != nil {
				errCh <- err
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Errorf("concurrent sweep/stage: %v", err)
	}
	for _, dir := range []string{root, workspace, partial} {
		info, err := os.Stat(dir)
		if err != nil {
			t.Errorf("structural staging dir removed during concurrent sweep: %s: %v", dir, err)
			continue
		}
		if !info.IsDir() || info.Mode().Perm() != 0o700 {
			t.Errorf("%s: mode = %v, want directory 0700", dir, info.Mode())
		}
	}
}
