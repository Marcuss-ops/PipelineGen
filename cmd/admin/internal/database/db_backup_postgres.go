// cmd/admin/internal/database/db_backup_postgres.go
//
// `admin db backup-postgres` produces a custom-format PostgreSQL dump,
// verifies it as a restorable archive with `pg_restore --list`, and
// atomically renames the temp file into place. Older daily dumps are pruned
// to -keep files. The dump runs inside the PostgreSQL container, so no
// password ever appears on a command line.
package database

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// RunDBBackupPostgres dumps the media database and verifies the archive.
func RunDBBackupPostgres(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("db backup-postgres", flag.ExitOnError)
	container := fs.String("container", "", "postgres container (default: $PIPELINEGEN_PG_CONTAINER, else auto-detect production/test)")
	user := fs.String("user", "pipelinegen", "postgres role")
	db := fs.String("db", "pipelinegen_media", "database")
	dir := fs.String("dir", "/var/backups/pipelinegen/postgres", "backup directory")
	keep := fs.Int("keep", 14, "number of daily dumps to keep")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("parse flags: %w", err)
	}

	c := *container
	if strings.TrimSpace(c) == "" {
		c = resolvePostgresContainer()
	}
	if c == "" {
		return fmt.Errorf("no PostgreSQL container found (pass -container or set PIPELINEGEN_PG_CONTAINER)")
	}
	if err := os.MkdirAll(*dir, 0o750); err != nil {
		return fmt.Errorf("mkdir %s: %w", *dir, err)
	}

	ts := time.Now().UTC().Format("20060102T150405Z")
	inContainer := fmt.Sprintf("/tmp/pipelinegen-backup-%s.dump", ts)
	tmp := filepath.Join(*dir, fmt.Sprintf("%s-%s.dump.tmp", *db, ts))
	finalPath := filepath.Join(*dir, fmt.Sprintf("%s-%s.dump", *db, ts))

	cleanup := func() {
		_ = os.Remove(tmp)
		_ = exec.CommandContext(context.Background(), "docker", "exec", c, "rm", "-f", inContainer).Run()
	}

	// pg_dump inside the container: no password on the command line; local
	// (container loopback) auth is trusted, or the role password is read from
	// the container environment.
	dump := exec.CommandContext(ctx, "docker", "exec", c,
		"pg_dump", "-U", *user, "-d", *db, "-Fc", "-Z", "6", "-f", inContainer)
	if out, err := dump.CombinedOutput(); err != nil {
		cleanup()
		return fmt.Errorf("pg_dump: %w: %s", err, strings.TrimSpace(string(out)))
	}

	cp := exec.CommandContext(ctx, "docker", "cp", c+":"+inContainer, tmp)
	if out, err := cp.CombinedOutput(); err != nil {
		cleanup()
		return fmt.Errorf("docker cp: %w: %s", err, strings.TrimSpace(string(out)))
	}

	// Verifica strutturale: il dump deve essere leggibile e contenere le tabelle chiave.
	f, err := os.Open(tmp)
	if err != nil {
		cleanup()
		return fmt.Errorf("open dump for verification: %w", err)
	}
	defer func() { _ = f.Close() }()
	list := exec.CommandContext(ctx, "docker", "exec", "-i", c, "pg_restore", "--list")
	list.Stdin = f
	listing, err := list.CombinedOutput()
	if err != nil {
		cleanup()
		return fmt.Errorf("pg_restore --list failed (dump non valido): %w: %s", err, strings.TrimSpace(string(listing)))
	}
	for _, want := range []string{"media_assets", "asset_locations", "outbox_events", "render_jobs"} {
		if !containsLine(string(listing), want) {
			cleanup()
			return fmt.Errorf("dump verification: missing table %q", want)
		}
	}
	if err := os.Chmod(tmp, 0o640); err != nil {
		cleanup()
		return fmt.Errorf("chmod dump: %w", err)
	}
	if err := os.Rename(tmp, finalPath); err != nil {
		cleanup()
		return fmt.Errorf("publish dump: %w", err)
	}
	// Remove the in-container temp file now that the host copy is verified.
	_ = exec.CommandContext(ctx, "docker", "exec", c, "rm", "-f", inContainer).Run()

	pruned, err := pruneOldDumps(*dir, *db, *keep)
	if err != nil {
		return fmt.Errorf("prune old dumps: %w", err)
	}
	info, err := os.Stat(finalPath)
	if err != nil {
		return fmt.Errorf("stat final dump: %w", err)
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{
		"path":          finalPath,
		"container":     c,
		"size_bytes":    info.Size(),
		"verified":      true,
		"pruned_old":    pruned,
		"completed_at":  time.Now().UTC().Format(time.RFC3339),
	})
}

// resolvePostgresContainer honours PIPELINEGEN_PG_CONTAINER, then prefers the
// production container name and falls back to the historical test name while
// an environment has not been split yet.
func resolvePostgresContainer() string {
	if v := strings.TrimSpace(os.Getenv("PIPELINEGEN_PG_CONTAINER")); v != "" {
		return v
	}
	for _, candidate := range []string{"pipelinegen-postgres", "pipelinegen-postgres-test"} {
		if exec.Command("docker", "inspect", "-f", "{{.Name}}", candidate).Run() == nil {
			return candidate
		}
	}
	return ""
}

func containsLine(listing, want string) bool {
	for _, line := range strings.Split(listing, "\n") {
		fields := strings.Fields(line)
		for _, field := range fields {
			if field == want {
				return true
			}
		}
	}
	return false
}

func pruneOldDumps(dir, db string, keep int) (int, error) {
	if keep <= 0 {
		return 0, nil
	}
	matches, err := filepath.Glob(filepath.Join(dir, db+"-*.dump"))
	if err != nil {
		return 0, err
	}
	sort.Slice(matches, func(i, j int) bool { return matches[i] > matches[j] })
	pruned := 0
	for i := keep; i < len(matches); i++ {
		if err := os.Remove(matches[i]); err != nil {
			return pruned, err
		}
		pruned++
	}
	return pruned, nil
}
