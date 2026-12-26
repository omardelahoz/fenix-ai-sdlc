package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// RequirementRequest represents a user-submitted development request in natural language
// (Pantalla 03 — Requerimientos: solicitar con lenguaje natural).
type RequirementRequest struct {
	ID          string    `json:"id"`
	ProjectName string    `json:"project_name"`
	FDLPath     string    `json:"fdl_path"`
	Type        string    `json:"type"`     // feature, bug, improvement, refactor
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Priority    string    `json:"priority"` // low, medium, high
	EventName   string    `json:"event_name"`
	Status      string    `json:"status"` // pending, running, awaiting_approval, completed, failed, rejected
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// ExecutionHistoryEntry records a completed, suspended, rejected, or failed pipeline run.
type ExecutionHistoryEntry struct {
	RunID           string    `json:"run_id"`
	RequestID       string    `json:"request_id,omitempty"`
	RequestTitle    string    `json:"request_title,omitempty"`
	ProjectName     string    `json:"project_name"`
	Provider        string    `json:"provider"`
	Status          string    `json:"status"`
	StagesTotal     int       `json:"stages_total"`
	StagesCompleted int       `json:"stages_completed"`
	GeneratedDir    string    `json:"generated_dir,omitempty"`
	GeneratedCount  int       `json:"generated_count,omitempty"`
	StartedAt       time.Time `json:"started_at"`
	CompletedAt     time.Time `json:"completed_at"`
	Duration        string    `json:"duration"`
}

// ApprovalAuditEntry records a traceable human gate decision (Pantalla 05 — Trazabilidad).
type ApprovalAuditEntry struct {
	ID        string    `json:"id"`
	RequestID string    `json:"request_id,omitempty"`
	StageName string    `json:"stage_name"`
	Decision  string    `json:"decision"` // approve, request_changes, reject
	Actor     string    `json:"actor"`
	Comment   string    `json:"comment,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

type uiStore struct {
	baseDir string
}

func newUIStore(artifactsDir string) *uiStore {
	base := filepath.Dir(artifactsDir)
	if base == "" || base == "." {
		base = "_fenix"
	}
	return &uiStore{baseDir: base}
}

func (st *uiStore) loadRequests() []RequirementRequest {
	var list []RequirementRequest
	_ = readJSONFile(filepath.Join(st.baseDir, "requests.json"), &list)
	if list == nil {
		return []RequirementRequest{}
	}
	return list
}

func (st *uiStore) saveRequests(list []RequirementRequest) error {
	return writeJSONFile(filepath.Join(st.baseDir, "requests.json"), list)
}

func (st *uiStore) loadHistory() []ExecutionHistoryEntry {
	var list []ExecutionHistoryEntry
	_ = readJSONFile(filepath.Join(st.baseDir, "history.json"), &list)
	if list == nil {
		return []ExecutionHistoryEntry{}
	}
	return list
}

func (st *uiStore) saveHistory(list []ExecutionHistoryEntry) error {
	return writeJSONFile(filepath.Join(st.baseDir, "history.json"), list)
}

func (st *uiStore) loadApprovals() []ApprovalAuditEntry {
	var list []ApprovalAuditEntry
	_ = readJSONFile(filepath.Join(st.baseDir, "approvals.json"), &list)
	if list == nil {
		return []ApprovalAuditEntry{}
	}
	return list
}

func (st *uiStore) saveApprovals(list []ApprovalAuditEntry) error {
	return writeJSONFile(filepath.Join(st.baseDir, "approvals.json"), list)
}

func nextRequestID(reqType string, existing []RequirementRequest) string {
	prefix := "FEAT"
	switch strings.ToLower(strings.TrimSpace(reqType)) {
	case "bug":
		prefix = "BUG"
	case "improvement":
		prefix = "IMP"
	case "refactor":
		prefix = "REF"
	}
	return fmt.Sprintf("%s-%03d", prefix, len(existing)+1)
}

func inferRequestType(title, description string) string {
	text := strings.ToLower(title + " " + description)
	bugKeywords := []string{"error", "bug", "falla", "fallo", "rompe", "roto", "crash", "fix", "corregir", "corrección", "arreglar", "no funciona", "problema", "incidencia", "doble cobro", "excepción", "500"}
	for _, kw := range bugKeywords {
		if strings.Contains(text, kw) {
			return "bug"
		}
	}
	refactorKeywords := []string{"refactor", "reorganizar", "limpiar código", "deuda técnica", "desacoplar", "modularizar", "migrar arquitectura"}
	for _, kw := range refactorKeywords {
		if strings.Contains(text, kw) {
			return "refactor"
		}
	}
	impKeywords := []string{"mejorar", "mejora", "optimizar", "optimización", "rendimiento", "performance", "más rápido", "acelerar", "actualizar", "ajustar"}
	for _, kw := range impKeywords {
		if strings.Contains(text, kw) {
			return "improvement"
		}
	}
	return "feature"
}

func mapRequestTypeToEvent(reqType string, availableEvents []string) string {
	prefer := "FeatureRequested"
	switch strings.ToLower(strings.TrimSpace(reqType)) {
	case "bug":
		prefer = "BugReported"
	case "improvement", "refactor":
		prefer = "ProductUpdated"
	}
	for _, ev := range availableEvents {
		if strings.EqualFold(ev, prefer) {
			return ev
		}
	}
	if len(availableEvents) > 0 {
		return availableEvents[0]
	}
	return "FeatureRequested"
}

func readJSONFile(path string, target any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, target)
}

func writeJSONFile(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}
