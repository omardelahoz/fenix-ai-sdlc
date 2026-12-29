package readiness

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// RigorTrack classifies the required discovery and definition governance depth (ADR-0025).
type RigorTrack string

const (
	TrackLight    RigorTrack = "Light"
	TrackStandard RigorTrack = "Standard"
	TrackDeep     RigorTrack = "Deep"
)

// RigorInput captures initiative characteristics used to pick the adaptive Rigor Track.
type RigorInput struct {
	IsBrownfield bool
	RequestType  string // bug, refactor, improvement, feature, greenfield
	Title        string
	Description  string
}

// RigorProfile defines measurable governance thresholds for the selected Rigor Track.
type RigorProfile struct {
	Track                    RigorTrack `json:"track"`
	Threshold                int        `json:"threshold"`                  // 65, 80, or 90
	AllowOpenRounds          bool       `json:"allow_open_rounds"`          // true: open rounds with human override
	RequireIndependentReview bool       `json:"require_independent_review"` // DEF-08 separation of duties
	Rationale                string     `json:"rationale"`
}

// ControlResult captures the deterministic evaluation of one DEF-01..DEF-08 control.
type ControlResult struct {
	ControlID string `json:"control_id"`
	Name      string `json:"name"`
	Weight    int    `json:"weight"`
	Status    string `json:"status"` // PASS, GAP
	Severity  string `json:"severity"` // CRITICAL, HIGH, MEDIUM
	Evidence  string `json:"evidence"`
}

// ReadinessReport summarizes deterministic definition maturity + independent review status.
type ReadinessReport struct {
	Track               RigorTrack      `json:"track"`
	Threshold           int             `json:"threshold"`
	Score               int             `json:"score"`
	Passed              bool            `json:"passed"`
	CriticalGaps        int             `json:"critical_gaps"`
	HumanOverride       bool            `json:"human_override,omitempty"`
	IndependentReviewer string          `json:"independent_reviewer,omitempty"`
	IndependentApproved bool            `json:"independent_approved"`
	Round               int             `json:"round"`
	Controls            []ControlResult `json:"controls"`
	GapSummary          []string        `json:"gap_summary,omitempty"`
}

// ClassifyRigor selects Light, Standard, or Deep rigor based on complexity and risk (ADR-0025).
func ClassifyRigor(in RigorInput) RigorProfile {
	low := strings.ToLower(in.Title + " " + in.Description)
	reqType := strings.ToLower(strings.TrimSpace(in.RequestType))

	highRiskKeywords := []string{
		"pago", "payment", "billing", "cobro", "oauth", "autenticaci", "auth",
		"seguridad", "security", "compliance", "multi-tenant", "multitenant",
		"microservicio", "microservice", "banc", "salud", "health", "finanz",
	}
	isHighRisk := false
	for _, kw := range highRiskKeywords {
		if strings.Contains(low, kw) {
			isHighRisk = true
			break
		}
	}

	// Greenfield products or high-risk domains require Deep rigor (>= 90%).
	if !in.IsBrownfield || reqType == "greenfield" || isHighRisk {
		reason := "Iniciativa nueva (Greenfield) o dominio de alto riesgo/complejidad"
		if isHighRisk && in.IsBrownfield {
			reason = "Cambio en repositorio existente con impacto de alto riesgo (seguridad/pagos/arquitectura)"
		}
		return RigorProfile{
			Track:                    TrackDeep,
			Threshold:                90,
			AllowOpenRounds:          true,
			RequireIndependentReview: true,
			Rationale:                reason,
		}
	}

	// Targeted bugfixes or minor refactors in an existing repo use Light rigor (>= 65%).
	if reqType == "bug" || reqType == "refactor" || strings.Contains(low, "hotfix") || strings.Contains(low, "typo") {
		return RigorProfile{
			Track:                    TrackLight,
			Threshold:                65,
			AllowOpenRounds:          true,
			RequireIndependentReview: false,
			Rationale:                "Corrección puntual o refactorización acotada en repositorio existente",
		}
	}

	// Standard new feature or improvement in an existing repo (>= 80%).
	return RigorProfile{
		Track:                    TrackStandard,
		Threshold:                80,
		AllowOpenRounds:          true,
		RequireIndependentReview: true,
		Rationale:                "Nueva funcionalidad o mejora en repositorio existente",
	}
}

// EvaluateDefinitionDocs deterministically scores definition artifacts against Policy #18 (DEF-01..DEF-08).
// Separation of duties (DEF-08): independentReviewerID MUST NOT be "product-analyst".
func EvaluateDefinitionDocs(projectRoot string, profile RigorProfile, round int, independentReviewerID string, independentApproved bool, humanOverride bool) *ReadinessReport {
	if round <= 0 {
		round = 1
	}
	corpus := loadDefinitionCorpus(projectRoot)
	low := strings.ToLower(corpus)

	controls := []ControlResult{
		evalControl("DEF-01", "Problema, objetivo y actores", 15, "CRITICAL",
			hasAny(low, "visión", "vision", "objetivo", "objective", "problema", "problem") &&
				hasAny(low, "usuario", "user", "actor", "rol", "role", "persona"),
			"Visión/objetivo y actores documentados",
			"Falta definir con claridad el problema/objetivo o los roles/actores del sistema"),

		evalControl("DEF-02", "Alcance explícito IN / OUT", 15, "CRITICAL",
			hasAny(low, "alcance", "scope", "mvp", "incluye") &&
				hasAny(low, "fuera de alcance", "out of scope", "no incluye", "exclusiones", "excluded", "non-goals"),
			"Alcance IN y OUT explícitamente delimitado",
			"Falta declarar explícitamente qué queda FUERA de alcance (Out of Scope)"),

		evalControl("DEF-03", "Reglas de negocio y casos borde", 15, "HIGH",
			hasAny(low, "regla", "rule", "validaci", "validation", "invariante", "invariant") &&
				hasAny(low, "borde", "edge", "error", "excepci", "exception", "fallo", "failure"),
			"Reglas de negocio y manejo de casos borde/errores documentados",
			"Falta detallar reglas de negocio, validaciones o casos borde/error"),

		evalControl("DEF-04", "Criterios de aceptación verificables", 15, "CRITICAL",
			(hasAny(low, "given", "dado") && hasAny(low, "when", "cuando") && hasAny(low, "then", "entonces")) ||
				hasAny(low, "criterios de aceptación", "criterio de aceptación", "acceptance criteria"),
			"Historias con criterios de aceptación verificables (Given/When/Then)",
			"Faltan criterios de aceptación verificables (Given/When/Then) por historia"),

		evalControl("DEF-05", "Requisitos no funcionales e integraciones", 10, "HIGH",
			hasAny(low, "no funcional", "non-functional", "nfr", "seguridad", "security", "latencia", "latency", "rendimiento", "performance", "integraci", "integration"),
			"Requisitos no funcionales y/o integraciones documentados",
			"Faltan requisitos no funcionales (seguridad, rendimiento, integraciones)"),

		evalControl("DEF-06", "Stack, plataforma y restricciones confirmadas", 10, "HIGH",
			hasAny(low, ".net", "c#", "go ", "golang", "node", "react", "angular", "flutter", "python", "java", "postgres", "sql", "sqlite", "web", "móvil", "mobile", "api") &&
				!hasAny(low, "tbd (confirmed via clarification", "tbd (defined by user"),
			"Stack tecnológico y plataforma confirmados sin placeholders TBD",
			"Stack tecnológico o plataforma aún sin confirmar (o contiene TBD)"),

		evalControl("DEF-07", "Cero vacíos críticos o marcadores pendientes", 10, "CRITICAL",
			len(strings.TrimSpace(corpus)) >= 250 &&
				!hasAny(low, "[critical_gap]", "por definir", "pendiente por definir", "todo: define"),
			"Documentación sustancial sin marcadores críticos abiertos",
			"Documentación demasiado breve (<250 chars) o con marcadores críticos sin resolver"),
	}

	// DEF-08: Strict separation of duties — product-analyst CANNOT self-approve!
	reviewerClean := strings.TrimSpace(independentReviewerID)
	isIndependent := independentApproved && reviewerClean != "" && !strings.EqualFold(reviewerClean, "product-analyst")
	def08Evidence := "Pendiente de revisión independiente (un agente distinto a product-analyst debe auditar)"
	if strings.EqualFold(reviewerClean, "product-analyst") {
		def08Evidence = "Rechazado: product-analyst no puede auto-aprobar su propia documentación (DEF-08)"
	} else if isIndependent {
		def08Evidence = fmt.Sprintf("Aprobado de forma independiente por %s", reviewerClean)
	}
	def08 := ControlResult{
		ControlID: "DEF-08",
		Name:      "Revisión independiente (separación de deberes)",
		Weight:    10,
		Status:    "GAP",
		Severity:  "CRITICAL",
		Evidence:  def08Evidence,
	}
	if isIndependent || !profile.RequireIndependentReview {
		def08.Status = "PASS"
		if !profile.RequireIndependentReview && !isIndependent {
			def08.Evidence = "Track Light: revisión independiente opcional"
		}
	}
	controls = append(controls, def08)

	score := 0
	critGaps := 0
	var gapSummary []string
	for _, c := range controls {
		if c.Status == "PASS" {
			score += c.Weight
		} else {
			if c.Severity == "CRITICAL" {
				critGaps++
			}
			gapSummary = append(gapSummary, fmt.Sprintf("[%s/%s] %s: %s", c.ControlID, c.Severity, c.Name, c.Evidence))
		}
	}

	passed := humanOverride || (score >= profile.Threshold && critGaps == 0)

	return &ReadinessReport{
		Track:               profile.Track,
		Threshold:           profile.Threshold,
		Score:               score,
		Passed:              passed,
		CriticalGaps:        critGaps,
		HumanOverride:       humanOverride,
		IndependentReviewer: reviewerClean,
		IndependentApproved: isIndependent,
		Round:               round,
		Controls:            controls,
		GapSummary:          gapSummary,
	}
}

func evalControl(id, name string, weight int, severity string, ok bool, passMsg, gapMsg string) ControlResult {
	if ok {
		return ControlResult{ControlID: id, Name: name, Weight: weight, Status: "PASS", Severity: severity, Evidence: passMsg}
	}
	return ControlResult{ControlID: id, Name: name, Weight: weight, Status: "GAP", Severity: severity, Evidence: gapMsg}
}

func hasAny(text string, needles ...string) bool {
	for _, n := range needles {
		if strings.Contains(text, n) {
			return true
		}
	}
	return false
}

func loadDefinitionCorpus(projectRoot string) string {
	candidates := []string{
		filepath.Join(projectRoot, "docs", "product-requirements.md"),
		filepath.Join(projectRoot, "docs", "backlog-epics-stories.md"),
		filepath.Join(projectRoot, "PROJECT_SPEC.md"),
		filepath.Join(projectRoot, "_fenix", "artifacts", "clarification-decisions.md"),
	}
	var b strings.Builder
	for _, p := range candidates {
		if raw, err := os.ReadFile(p); err == nil && len(raw) > 0 {
			b.Write(raw)
			b.WriteString("\n\n")
		}
	}
	return b.String()
}

// ReadyForIndependentReview checks DEF-01..DEF-07 without penalizing DEF-08 (which is 10 pts
// and can only be awarded after an independent reviewer runs DefinitionAudit).
// For Light tracks (no independent review required), this matches the full report verdict.
func ReadyForIndependentReview(report *ReadinessReport, profile RigorProfile) bool {
	if report == nil {
		return false
	}
	if report.HumanOverride {
		return true
	}
	if !profile.RequireIndependentReview {
		return report.Score >= profile.Threshold && report.CriticalGaps == 0
	}
	scoreWithoutDEF08 := 0
	critGapsWithoutDEF08 := 0
	def08Weight := 0
	for _, c := range report.Controls {
		if strings.EqualFold(c.ControlID, "DEF-08") {
			def08Weight = c.Weight
			continue
		}
		if c.Status == "PASS" {
			scoreWithoutDEF08 += c.Weight
		} else if c.Severity == "CRITICAL" {
			critGapsWithoutDEF08++
		}
	}
	minNeeded := profile.Threshold - def08Weight
	if minNeeded < 0 {
		minNeeded = 0
	}
	return critGapsWithoutDEF08 == 0 && scoreWithoutDEF08 >= minNeeded
}

// GapSummaryExcludingDEF08 returns human-readable gaps for DEF-01..DEF-07 only.
func (r *ReadinessReport) GapSummaryExcludingDEF08() []string {
	if r == nil {
		return nil
	}
	var gaps []string
	for _, c := range r.Controls {
		if strings.EqualFold(c.ControlID, "DEF-08") || c.Status == "PASS" {
			continue
		}
		gaps = append(gaps, fmt.Sprintf("[%s/%s] %s: %s", c.ControlID, c.Severity, c.Name, c.Evidence))
	}
	return gaps
}

// FormatMarkdown renders a clean summary for agent prompts and UI display.
func (r *ReadinessReport) FormatMarkdown() string {
	var b strings.Builder
	verdict := "PENDIENTE (NO SUFICIENTE)"
	if r.Passed {
		verdict = "APROBADO (DEFINICIÓN SUFICIENTE)"
		if r.HumanOverride {
			verdict = "APROBADO POR OVERRIDE HUMANO"
		}
	}
	b.WriteString(fmt.Sprintf("## Definition Readiness — Track %s (Ronda %d)\n\n", r.Track, r.Round))
	b.WriteString(fmt.Sprintf("- **Puntaje:** %d%% (umbral requerido: %d%%)\n", r.Score, r.Threshold))
	b.WriteString(fmt.Sprintf("- **Vacíos CRITICAL:** %d\n", r.CriticalGaps))
	b.WriteString(fmt.Sprintf("- **Veredicto:** %s\n\n", verdict))
	for _, c := range r.Controls {
		b.WriteString(fmt.Sprintf("- **[%s] %s (%d pts):** %s — %s\n", c.Status, c.ControlID, c.Weight, c.Name, c.Evidence))
	}
	return b.String()
}
