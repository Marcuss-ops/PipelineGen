package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
)

// VideoCertificateStore is the persistent L2 store for assemblyready.ProbeVideo
// certificates (TP-15). It lives in its own SQLite file under the disposable
// cache directory: derived data, no migration ledger coupling with the media
// or jobs planes. A missing/corrupt entry is a cache miss and never an error
// that blocks certification.
type VideoCertificateStore struct {
	db *SQLiteDB
}

var _ assemblyready.CertificateStore = (*VideoCertificateStore)(nil)

const videoCertificatesSchema = `
CREATE TABLE IF NOT EXISTS video_certificates (
	cache_key TEXT PRIMARY KEY,
	facts_json TEXT NOT NULL,
	created_at TEXT NOT NULL,
	last_used_at TEXT NOT NULL
)`

// OpenVideoCertificateStore opens (or creates) the certificate cache database
// at path and ensures its table exists.
func OpenVideoCertificateStore(path string, log *zap.Logger) (*VideoCertificateStore, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("video certificates: create dir: %w", err)
	}
	db, err := OpenSQLiteDB(path, log)
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(videoCertificatesSchema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("video certificates: ensure schema: %w", err)
	}
	return &VideoCertificateStore{db: db}, nil
}

// Load returns the cached facts for key. Missing rows are (zero, false, nil).
func (s *VideoCertificateStore) Load(ctx context.Context, key string) (assemblyready.VideoFacts, bool, error) {
	if s == nil || s.db == nil {
		return assemblyready.VideoFacts{}, false, nil
	}
	var raw string
	err := s.db.QueryRowContext(ctx,
		`SELECT facts_json FROM video_certificates WHERE cache_key = ?`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return assemblyready.VideoFacts{}, false, nil
	}
	if err != nil {
		return assemblyready.VideoFacts{}, false, fmt.Errorf("video certificates: load %s: %w", key, err)
	}
	var metadata map[string]string
	if err := json.Unmarshal([]byte(raw), &metadata); err != nil {
		return assemblyready.VideoFacts{}, false, fmt.Errorf("video certificates: decode %s: %w", key, err)
	}
	facts, ok := assemblyready.FromMetadata(func(k string) string { return metadata[k] })
	if !ok {
		return assemblyready.VideoFacts{}, false, nil
	}
	return facts, true, nil
}

// Save upserts the certificate facts for key.
func (s *VideoCertificateStore) Save(ctx context.Context, key string, facts assemblyready.VideoFacts) error {
	if s == nil || s.db == nil {
		return nil
	}
	raw, err := json.Marshal(facts.Metadata())
	if err != nil {
		return fmt.Errorf("video certificates: encode %s: %w", key, err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO video_certificates (cache_key, facts_json, created_at, last_used_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(cache_key) DO UPDATE SET
			facts_json = excluded.facts_json,
			last_used_at = excluded.last_used_at`,
		key, string(raw), now, now)
	if err != nil {
		return fmt.Errorf("video certificates: save %s: %w", key, err)
	}
	return nil
}

// Close releases the underlying database handle.
func (s *VideoCertificateStore) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	db := s.db
	s.db = nil
	return db.Close()
}
