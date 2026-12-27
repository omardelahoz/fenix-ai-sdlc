package storage

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Project represents a registered Fénix project located at any directory/drive on disk.
type Project struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	RootPath        string    `json:"root_path"`
	Description     string    `json:"description,omitempty"`
	DefaultProvider string    `json:"default_provider,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// RequestRecord stores a natural-language development request scoped to a project.
type RequestRecord struct {
	ID          string    `json:"id"`
	ProjectID   string    `json:"project_id"`
	ProjectName string    `json:"project_name"`
	FDLPath     string    `json:"fdl_path"`
	Type        string    `json:"type"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Priority    string    `json:"priority"`
	EventName   string    `json:"event_name"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// ExecutionRecord stores the outcome and metrics of a pipeline execution.
type ExecutionRecord struct {
	RunID             string    `json:"run_id"`
	ProjectID         string    `json:"project_id"`
	RequestID         string    `json:"request_id,omitempty"`
	RequestTitle      string    `json:"request_title,omitempty"`
	ProjectName       string    `json:"project_name"`
	Provider          string    `json:"provider"`
	Status            string    `json:"status"`
	StagesTotal       int       `json:"stages_total"`
	StagesCompleted   int       `json:"stages_completed"`
	GeneratedDir      string    `json:"generated_dir,omitempty"`
	GeneratedCount    int       `json:"generated_count,omitempty"`
	PolicyManifestSHA string    `json:"policy_manifest_sha,omitempty"`
	StartedAt         time.Time `json:"started_at"`
	CompletedAt       time.Time `json:"completed_at"`
	Duration          string    `json:"duration"`
	ErrorMessage      string    `json:"error_message,omitempty"`
}

// ApprovalRecord stores a traceable human gate decision.
type ApprovalRecord struct {
	ID        string    `json:"id"`
	ProjectID string    `json:"project_id"`
	RequestID string    `json:"request_id,omitempty"`
	RunID     string    `json:"run_id,omitempty"`
	StageName string    `json:"stage_name"`
	Decision  string    `json:"decision"`
	Actor     string    `json:"actor"`
	Comment   string    `json:"comment,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

var reNonSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(s string) string {
	sl := reNonSlug.ReplaceAllString(strings.ToLower(strings.TrimSpace(s)), "-")
	sl = strings.Trim(sl, "-")
	if sl == "" {
		return "project"
	}
	return sl
}

// UpsertProject registers an existing directory (on any drive/path) or updates its metadata.
func (s *Store) UpsertProject(name, rootPath, description string) (*Project, error) {
	if strings.TrimSpace(rootPath) == "" {
		return nil, fmt.Errorf("project root_path is required")
	}
	absPath, err := filepath.Abs(filepath.Clean(rootPath))
	if err != nil {
		return nil, fmt.Errorf("invalid project path %q: %w", rootPath, err)
	}
	info, err := os.Stat(absPath)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("project directory does not exist: %s", absPath)
	}
	if strings.TrimSpace(name) == "" {
		name = filepath.Base(absPath)
	}

	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339)

	if existing, err := s.FindProjectByPath(absPath); err == nil && existing != nil {
		if description == "" {
			description = existing.Description
		}
		_, err := s.db.Exec(
			`UPDATE projects SET name = ?, description = ?, updated_at = ? WHERE id = ?`,
			name, description, nowStr, existing.ID,
		)
		if err != nil {
			return nil, err
		}
		existing.Name = name
		existing.Description = description
		existing.UpdatedAt = now
		return existing, nil
	}

	baseID := slugify(name)
	id := baseID
	for suffix := 2; ; suffix++ {
		if _, err := s.GetProject(id); err != nil {
			break
		}
		id = fmt.Sprintf("%s-%d", baseID, suffix)
	}

	_, err = s.db.Exec(
		`INSERT INTO projects (id, name, root_path, description, default_provider, created_at, updated_at) VALUES (?, ?, ?, ?, '', ?, ?)`,
		id, name, absPath, description, nowStr, nowStr,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to register project: %w", err)
	}

	return &Project{
		ID:          id,
		Name:        name,
		RootPath:    absPath,
		Description: description,
		CreatedAt:   now,
		UpdatedAt:   now,
	}, nil
}

// ListProjects returns all registered projects ordered by most recently updated.
func (s *Store) ListProjects() ([]Project, error) {
	rows, err := s.db.Query(`SELECT id, name, root_path, description, default_provider, created_at, updated_at FROM projects ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []Project
	for rows.Next() {
		var p Project
		var createdStr, updatedStr string
		if err := rows.Scan(&p.ID, &p.Name, &p.RootPath, &p.Description, &p.DefaultProvider, &createdStr, &updatedStr); err != nil {
			return nil, err
		}
		p.CreatedAt, _ = time.Parse(time.RFC3339, createdStr)
		p.UpdatedAt, _ = time.Parse(time.RFC3339, updatedStr)
		list = append(list, p)
	}
	if list == nil {
		return []Project{}, nil
	}
	return list, nil
}

// GetProject returns a single project by ID.
func (s *Store) GetProject(id string) (*Project, error) {
	var p Project
	var createdStr, updatedStr string
	err := s.db.QueryRow(
		`SELECT id, name, root_path, description, default_provider, created_at, updated_at FROM projects WHERE id = ?`,
		id,
	).Scan(&p.ID, &p.Name, &p.RootPath, &p.Description, &p.DefaultProvider, &createdStr, &updatedStr)
	if err != nil {
		return nil, err
	}
	p.CreatedAt, _ = time.Parse(time.RFC3339, createdStr)
	p.UpdatedAt, _ = time.Parse(time.RFC3339, updatedStr)
	return &p, nil
}

// FindProjectByPath looks up a project by its normalized absolute root path.
func (s *Store) FindProjectByPath(rootPath string) (*Project, error) {
	absPath, err := filepath.Abs(filepath.Clean(rootPath))
	if err != nil {
		return nil, err
	}
	var p Project
	var createdStr, updatedStr string
	err = s.db.QueryRow(
		`SELECT id, name, root_path, description, default_provider, created_at, updated_at FROM projects WHERE lower(root_path) = lower(?)`,
		absPath,
	).Scan(&p.ID, &p.Name, &p.RootPath, &p.Description, &p.DefaultProvider, &createdStr, &updatedStr)
	if err != nil {
		return nil, err
	}
	p.CreatedAt, _ = time.Parse(time.RFC3339, createdStr)
	p.UpdatedAt, _ = time.Parse(time.RFC3339, updatedStr)
	return &p, nil
}

// RemoveProject unregisters a project from SQLite without deleting any files on disk.
func (s *Store) RemoveProject(id string) error {
	res, err := s.db.Exec(`DELETE FROM projects WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// CreateRequest persists a natural-language request.
func (s *Store) CreateRequest(req RequestRecord) error {
	_, err := s.db.Exec(
		`INSERT INTO requests (id, project_id, fdl_path, type, title, description, priority, event_name, status, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		req.ID, req.ProjectID, req.FDLPath, req.Type, req.Title, req.Description, req.Priority, req.EventName, req.Status,
		req.CreatedAt.UTC().Format(time.RFC3339), req.UpdatedAt.UTC().Format(time.RFC3339),
	)
	return err
}

// UpdateRequestStatus updates a request's lifecycle status.
func (s *Store) UpdateRequestStatus(id, status string) error {
	_, err := s.db.Exec(
		`UPDATE requests SET status = ?, updated_at = ? WHERE id = ?`,
		status, time.Now().UTC().Format(time.RFC3339), id,
	)
	return err
}

// ListRequests returns requests (filtered by projectID if non-empty), newest first.
func (s *Store) ListRequests(projectID string) ([]RequestRecord, error) {
	query := `SELECT r.id, r.project_id, p.name, r.fdl_path, r.type, r.title, r.description, r.priority, r.event_name, r.status, r.created_at, r.updated_at
	          FROM requests r JOIN projects p ON p.id = r.project_id`
	var args []any
	if projectID != "" {
		query += ` WHERE r.project_id = ?`
		args = append(args, projectID)
	}
	query += ` ORDER BY r.created_at DESC LIMIT 100`

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []RequestRecord
	for rows.Next() {
		var r RequestRecord
		var cStr, uStr string
		if err := rows.Scan(&r.ID, &r.ProjectID, &r.ProjectName, &r.FDLPath, &r.Type, &r.Title, &r.Description, &r.Priority, &r.EventName, &r.Status, &cStr, &uStr); err != nil {
			return nil, err
		}
		r.CreatedAt, _ = time.Parse(time.RFC3339, cStr)
		r.UpdatedAt, _ = time.Parse(time.RFC3339, uStr)
		list = append(list, r)
	}
	if list == nil {
		return []RequestRecord{}, nil
	}
	return list, nil
}

// CountRequests returns total requests stored (used to generate sequential FEAT-001 IDs).
func (s *Store) CountRequests() int {
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM requests`).Scan(&n)
	return n
}

// RecordExecution inserts a pipeline execution history record.
func (s *Store) RecordExecution(ex ExecutionRecord) error {
	_, _ = s.db.Exec(`ALTER TABLE executions ADD COLUMN error_message TEXT DEFAULT ''`)
	_, err := s.db.Exec(
		`INSERT OR REPLACE INTO executions
		 (run_id, project_id, request_id, request_title, project_name, provider, status, stages_total, stages_completed, generated_dir, generated_count, policy_manifest_sha, started_at, completed_at, duration, error_message)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ex.RunID, ex.ProjectID, ex.RequestID, ex.RequestTitle, ex.ProjectName, ex.Provider, ex.Status,
		ex.StagesTotal, ex.StagesCompleted, ex.GeneratedDir, ex.GeneratedCount, ex.PolicyManifestSHA,
		ex.StartedAt.UTC().Format(time.RFC3339), ex.CompletedAt.UTC().Format(time.RFC3339), ex.Duration, ex.ErrorMessage,
	)
	return err
}

// ListExecutions returns execution history (filtered by projectID if non-empty), newest first.
func (s *Store) ListExecutions(projectID string, limit int) ([]ExecutionRecord, error) {
	_, _ = s.db.Exec(`ALTER TABLE executions ADD COLUMN error_message TEXT DEFAULT ''`)
	if limit <= 0 {
		limit = 50
	}
	query := `SELECT run_id, project_id, request_id, request_title, project_name, provider, status, stages_total, stages_completed, generated_dir, generated_count, policy_manifest_sha, started_at, completed_at, duration, COALESCE(error_message, '') FROM executions`
	var args []any
	if projectID != "" {
		query += ` WHERE project_id = ?`
		args = append(args, projectID)
	}
	query += ` ORDER BY completed_at DESC LIMIT ?`
	args = append(args, limit)

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []ExecutionRecord
	for rows.Next() {
		var ex ExecutionRecord
		var sStr, cStr string
		if err := rows.Scan(&ex.RunID, &ex.ProjectID, &ex.RequestID, &ex.RequestTitle, &ex.ProjectName, &ex.Provider, &ex.Status,
			&ex.StagesTotal, &ex.StagesCompleted, &ex.GeneratedDir, &ex.GeneratedCount, &ex.PolicyManifestSHA, &sStr, &cStr, &ex.Duration, &ex.ErrorMessage); err != nil {
			return nil, err
		}
		ex.StartedAt, _ = time.Parse(time.RFC3339, sStr)
		ex.CompletedAt, _ = time.Parse(time.RFC3339, cStr)
		list = append(list, ex)
	}
	if list == nil {
		return []ExecutionRecord{}, nil
	}
	return list, nil
}

// RecordApproval inserts an auditable human gate decision.
func (s *Store) RecordApproval(ap ApprovalRecord) error {
	_, err := s.db.Exec(
		`INSERT INTO approvals (id, project_id, request_id, run_id, stage_name, decision, actor, comment, timestamp)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ap.ID, ap.ProjectID, ap.RequestID, ap.RunID, ap.StageName, ap.Decision, ap.Actor, ap.Comment,
		ap.Timestamp.UTC().Format(time.RFC3339),
	)
	return err
}

// ListApprovals returns recorded human gate decisions, newest first.
func (s *Store) ListApprovals(projectID string, limit int) ([]ApprovalRecord, error) {
	if limit <= 0 {
		limit = 50
	}
	query := `SELECT id, project_id, request_id, run_id, stage_name, decision, actor, comment, timestamp FROM approvals`
	var args []any
	if projectID != "" {
		query += ` WHERE project_id = ?`
		args = append(args, projectID)
	}
	query += ` ORDER BY timestamp DESC LIMIT ?`
	args = append(args, limit)

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []ApprovalRecord
	for rows.Next() {
		var ap ApprovalRecord
		var tStr string
		if err := rows.Scan(&ap.ID, &ap.ProjectID, &ap.RequestID, &ap.RunID, &ap.StageName, &ap.Decision, &ap.Actor, &ap.Comment, &tStr); err != nil {
			return nil, err
		}
		ap.Timestamp, _ = time.Parse(time.RFC3339, tStr)
		list = append(list, ap)
	}
	if list == nil {
		return []ApprovalRecord{}, nil
	}
	return list, nil
}

// SetSetting upserts a key/value preference in SQLite.
func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(
		`INSERT INTO settings (key, value, updated_at) VALUES (?, ?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		key, value, time.Now().UTC().Format(time.RFC3339),
	)
	return err
}

// GetSetting retrieves a stored preference by key.
func (s *Store) GetSetting(key string) (string, bool) {
	var val string
	if err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&val); err != nil {
		return "", false
	}
	return val, true
}
