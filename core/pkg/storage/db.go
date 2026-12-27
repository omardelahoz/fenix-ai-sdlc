package storage

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Store wraps a pure-Go embedded SQLite database (~/.fenix/fenix.db) per ADR-0021.
type Store struct {
	db   *sql.DB
	path string
}

// DefaultDBPath returns FENIX_DB_PATH if set, otherwise <UserHome>/.fenix/fenix.db.
func DefaultDBPath() string {
	if env := strings.TrimSpace(os.Getenv("FENIX_DB_PATH")); env != "" {
		return env
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return filepath.Join("_fenix", "fenix.db")
	}
	return filepath.Join(home, ".fenix", "fenix.db")
}

// Open initializes (or opens) the SQLite database at dbPath with WAL mode and runs schema migrations.
func Open(dbPath string) (*Store, error) {
	if strings.TrimSpace(dbPath) == "" {
		dbPath = DefaultDBPath()
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("failed to create db directory for %s: %w", dbPath, err)
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open sqlite db %s: %w", dbPath, err)
	}
	// SQLite works best with a single writer connection pool in WAL mode.
	db.SetMaxOpenConns(1)

	pragmas := []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA foreign_keys=ON;",
		"PRAGMA busy_timeout=5000;",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("failed to apply pragma %q: %w", p, err)
		}
	}

	st := &Store{db: db, path: dbPath}
	if err := st.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return st, nil
}

// Path returns the filesystem path of the SQLite database file.
func (s *Store) Path() string { return s.path }

// Close closes the underlying database connection.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) migrate() error {
	const schemaV1 = `
CREATE TABLE IF NOT EXISTS schema_migrations (
  version     INTEGER PRIMARY KEY,
  applied_at  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS projects (
  id               TEXT PRIMARY KEY,
  name             TEXT NOT NULL,
  root_path        TEXT NOT NULL UNIQUE,
  description      TEXT DEFAULT '',
  default_provider TEXT DEFAULT '',
  created_at       TEXT NOT NULL,
  updated_at       TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS requests (
  id           TEXT PRIMARY KEY,
  project_id   TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  fdl_path     TEXT NOT NULL,
  type         TEXT NOT NULL,
  title        TEXT NOT NULL,
  description  TEXT DEFAULT '',
  priority     TEXT NOT NULL,
  event_name   TEXT NOT NULL,
  status       TEXT NOT NULL,
  created_at   TEXT NOT NULL,
  updated_at   TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS executions (
  run_id              TEXT PRIMARY KEY,
  project_id          TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  request_id          TEXT DEFAULT '',
  request_title       TEXT DEFAULT '',
  project_name        TEXT DEFAULT '',
  provider            TEXT NOT NULL,
  status              TEXT NOT NULL,
  stages_total        INTEGER DEFAULT 0,
  stages_completed    INTEGER DEFAULT 0,
  generated_dir       TEXT DEFAULT '',
  generated_count     INTEGER DEFAULT 0,
  policy_manifest_sha TEXT DEFAULT '',
  started_at          TEXT NOT NULL,
  completed_at        TEXT NOT NULL,
  duration            TEXT DEFAULT '',
  error_message       TEXT DEFAULT ''
);

CREATE TABLE IF NOT EXISTS approvals (
  id          TEXT PRIMARY KEY,
  project_id  TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  request_id  TEXT DEFAULT '',
  run_id      TEXT DEFAULT '',
  stage_name  TEXT NOT NULL,
  decision    TEXT NOT NULL,
  actor       TEXT NOT NULL,
  comment     TEXT DEFAULT '',
  timestamp   TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS settings (
  key        TEXT PRIMARY KEY,
  value      TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
`
	if _, err := s.db.Exec(schemaV1); err != nil {
		return fmt.Errorf("sqlite schema v1 migration failed: %w", err)
	}
	_, _ = s.db.Exec(
		`INSERT OR IGNORE INTO schema_migrations (version, applied_at) VALUES (1, ?)`,
		time.Now().UTC().Format(time.RFC3339),
	)
	return nil
}
