package clarification

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Priority classifies how critical a clarification question is (ADR-0017).
const (
	PriorityCritical    = "Critical"
	PriorityHigh        = "High"
	PriorityRecommended = "Recommended"
)

// Question represents a single consolidated clarification question with suggested options.
type Question struct {
	ID            string   `json:"id"`
	Category      string   `json:"category"` // stack, platform, auth, scope, integration
	Priority      string   `json:"priority"`
	Prompt        string   `json:"prompt"`
	Options       []string `json:"options,omitempty"`
	AllowFreeText bool     `json:"allow_free_text"`
	Answer        string   `json:"answer,omitempty"`
}

// Session represents a persisted ClarificationTask artifact (ADR-0017: Questions as Artifacts).
type Session struct {
	ID          string     `json:"id"`
	RequestID   string     `json:"request_id"`
	ProjectName string     `json:"project_name"`
	FDLPath     string     `json:"fdl_path"`
	EventName   string     `json:"event_name"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Status      string     `json:"status"` // pending, answered
	Questions   []Question `json:"questions"`
	CreatedAt   time.Time  `json:"created_at"`
	AnsweredAt  *time.Time `json:"answered_at,omitempty"`
}

// AssessInput provides the request and repository context for ambiguity detection.
type AssessInput struct {
	RequestID    string
	ProjectName  string
	FDLPath      string
	EventName    string
	Title        string
	Description  string
	IsBrownfield bool
	KnownStacks  []string
}

// AssessRequest analyzes whether a user request is too vague or missing critical technical
// decisions (stack, UI platform, authentication, business scope) and builds up to 5 grouped questions.
// Returns (session, true) when clarification is needed, or (nil, false) when ready to execute.
func AssessRequest(in AssessInput) (*Session, bool) {
	combined := strings.ToLower(strings.TrimSpace(in.Title + " " + in.Description))
	var questions []Question

	// 1. Tech stack check (critical for greenfield projects when no stack is mentioned)
	if !in.IsBrownfield && len(in.KnownStacks) == 0 && !mentionsAny(combined, []string{
		"go ", "golang", "node", "typescript", "javascript", "python", "fastapi", "django",
		".net", "c#", "csharp", "java", "spring", "rust", "php", "laravel", "ruby",
		"postgres", "mysql", "sqlite", "mongo", "sql server",
	}) {
		questions = append(questions, Question{
			ID:            "Q-STACK",
			Category:      "stack",
			Priority:      PriorityCritical,
			Prompt:        "¿Qué stack tecnológico prefieres para construir este proyecto?",
			Options:       []string{"Go + HTML/React + PostgreSQL", ".NET (C#) + SQL Server", "Node.js (TypeScript) + React + PostgreSQL", "Python (FastAPI) + PostgreSQL"},
			AllowFreeText: true,
		})
	}

	// 2. Target UI / Platform check
	if !mentionsAny(combined, []string{
		"web", "html", "react", "vue", "angular", "spa", "desktop", "wpf", "xaml", "maui",
		"avalonia", "mobile", "móvil", "flutter", "android", "ios", "cli", "consola", "solo api", "api rest",
	}) {
		questions = append(questions, Question{
			ID:            "Q-PLATFORM",
			Category:      "platform",
			Priority:      PriorityHigh,
			Prompt:        "¿Qué tipo de interfaz o plataforma debe tener la solución?",
			Options:       []string{"Aplicación Web responsive (HTML/React)", "Aplicación Desktop (XAML / WPF / MAUI)", "Solo API REST / Microservicio", "Aplicación Móvil (Flutter)"},
			AllowFreeText: true,
		})
	}

	// 3. Authentication & roles check (for feature/new product requests)
	if !mentionsAny(combined, []string{
		"jwt", "oauth", "auth", "autentic", "login", "sso", "sin login", "públic", "public", "interno", "roles",
	}) && len(strings.TrimSpace(in.Description)) < 140 {
		questions = append(questions, Question{
			ID:            "Q-AUTH",
			Category:      "auth",
			Priority:      PriorityHigh,
			Prompt:        "¿Qué esquema de usuarios y autenticación necesitas?",
			Options:       []string{"JWT con roles (Admin / Usuario)", "OAuth2 / SSO corporativo", "Sin autenticación (uso interno / público)"},
			AllowFreeText: true,
		})
	}

	// 4. Database / persistence check when not mentioned
	if !in.IsBrownfield && !mentionsAny(combined, []string{
		"postgres", "postgresql", "mysql", "sqlite", "mongo", "sql server", "sqlserver", "dynamodb", "firestore", "sin base de datos",
	}) {
		questions = append(questions, Question{
			ID:            "Q-DB",
			Category:      "database",
			Priority:      PriorityHigh,
			Prompt:        "¿Qué motor de base de datos o persistencia prefieres?",
			Options:       []string{"PostgreSQL", "SQL Server", "SQLite (embebida local)", "MySQL / MariaDB", "Sin base de datos (en memoria / archivos)"},
			AllowFreeText: true,
		})
	}

	// 5. Scope & key acceptance criteria check when description is very brief/vague
	if len(strings.TrimSpace(in.Description)) < 80 {
		questions = append(questions, Question{
			ID:            "Q-SCOPE",
			Category:      "scope",
			Priority:      PriorityRecommended,
			Prompt:        "Tu descripción es breve. ¿Cuáles son las funcionalidades o reglas de negocio imprescindibles en esta primera entrega?",
			Options:       []string{"MVP mínimo funcional (CRUD + validaciones básicas)", "Flujo completo con notificaciones y auditoría"},
			AllowFreeText: true,
		})
	}

	// 6. External integrations & notifications check for new/brief requests
	if !in.IsBrownfield && len(strings.TrimSpace(in.Description)) < 120 && !mentionsAny(combined, []string{
		"stripe", "paypal", "smtp", "correo", "email", "whatsapp", "sms", "sin integraciones", "webhook",
	}) {
		questions = append(questions, Question{
			ID:            "Q-INTEGRATIONS",
			Category:      "integration",
			Priority:      PriorityRecommended,
			Prompt:        "¿Requiere integraciones externas (pagos, correo, mensajería, ERP, Azure DevOps)?",
			Options:       []string{"Ninguna por ahora", "Notificaciones por correo (SMTP)", "Pasarela de pagos (Stripe / MercadoPago)", "Integración vía Webhooks / API externa"},
			AllowFreeText: true,
		})
	}

	// 7. Deployment / target environment check for greenfield requests
	if !in.IsBrownfield && len(strings.TrimSpace(in.Description)) < 100 && !mentionsAny(combined, []string{
		"docker", "kubernetes", "azure", "aws", "gcp", "local", "on-premise", "servidor", "nube", "cloud",
	}) {
		questions = append(questions, Question{
			ID:            "Q-DEPLOY",
			Category:      "deployment",
			Priority:      PriorityRecommended,
			Prompt:        "¿Dónde se va a ejecutar o desplegar la aplicación?",
			Options:       []string{"Local / Contenedor Docker", "Nube (Azure / AWS / GCP)", "Servidor On-Premise corporativo"},
			AllowFreeText: true,
		})
	}

	if len(questions) == 0 {
		return nil, false
	}
	const maxQuestions = 10
	if len(questions) > maxQuestions {
		questions = questions[:maxQuestions]
	}

	return &Session{
		ID:          fmt.Sprintf("CLR-%d", time.Now().Unix()),
		RequestID:   in.RequestID,
		ProjectName: in.ProjectName,
		FDLPath:     in.FDLPath,
		EventName:   in.EventName,
		Title:       in.Title,
		Description: in.Description,
		Status:      "pending",
		Questions:   questions,
		CreatedAt:   time.Now().UTC(),
	}, true
}

// SavePending persists pending.json and pending.md under <baseDir>/clarifications/.
func SavePending(baseDir string, s *Session) error {
	dir := filepath.Join(baseDir, "clarifications")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "pending.json"), raw, 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "pending.md"), []byte(FormatMarkdown(s)), 0o644)
}

// LoadPending loads an active pending clarification session if present.
func LoadPending(baseDir string) (*Session, error) {
	raw, err := os.ReadFile(filepath.Join(baseDir, "clarifications", "pending.json"))
	if err != nil {
		return nil, err
	}
	var s Session
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// ResolveAnswers records user answers, persists answered.md (ADR-0017 Questions as Artifacts),
// removes pending.json, and returns the formatted context block for downstream agents.
func ResolveAnswers(baseDir string, s *Session, answers map[string]string) (string, error) {
	if s == nil {
		return "", fmt.Errorf("clarification session is nil")
	}
	now := time.Now().UTC()
	s.Status = "answered"
	s.AnsweredAt = &now
	for i := range s.Questions {
		if ans, ok := answers[s.Questions[i].ID]; ok {
			s.Questions[i].Answer = strings.TrimSpace(ans)
		}
	}

	dir := filepath.Join(baseDir, "clarifications")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	md := FormatMarkdown(s)
	if err := os.WriteFile(filepath.Join(dir, "answered.md"), []byte(md), 0o644); err != nil {
		return "", err
	}
	_ = os.Remove(filepath.Join(dir, "pending.json"))
	_ = os.Remove(filepath.Join(dir, "pending.md"))
	return md, nil
}

// FormatMarkdown renders a clarification session as a durable Markdown artifact.
func FormatMarkdown(s *Session) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Clarification Artifact — %s (%s)\n\n", s.Title, s.RequestID)
	fmt.Fprintf(&b, "- **Session ID:** `%s`\n", s.ID)
	fmt.Fprintf(&b, "- **Project:** %s\n", s.ProjectName)
	fmt.Fprintf(&b, "- **Status:** %s\n\n", s.Status)
	b.WriteString("## Questions & Decisions\n\n")
	for _, q := range s.Questions {
		fmt.Fprintf(&b, "### [%s] %s (%s)\n", q.Priority, q.ID, q.Category)
		fmt.Fprintf(&b, "**Question:** %s\n\n", q.Prompt)
		if q.Answer != "" {
			fmt.Fprintf(&b, "**Confirmed Decision:** %s\n\n", q.Answer)
		} else {
			fmt.Fprintf(&b, "**Suggested Options:** %s\n\n", strings.Join(q.Options, " | "))
		}
	}
	return strings.TrimSpace(b.String()) + "\n"
}

func mentionsAny(text string, keywords []string) bool {
	for _, kw := range keywords {
		if strings.Contains(text, kw) {
			return true
		}
	}
	return false
}
