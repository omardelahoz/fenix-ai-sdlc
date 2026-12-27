package clarification

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAssessRequest_VagueRequestTriggersClarification(t *testing.T) {
	sess, needed := AssessRequest(AssessInput{
		RequestID:   "FEAT-001",
		ProjectName: "CitasMedicas",
		Title:       "App de citas médicas",
		Description: "Quiero una app para gestionar citas",
	})
	if !needed || sess == nil {
		t.Fatalf("expected vague request to require clarification")
	}
	if len(sess.Questions) < 3 {
		t.Fatalf("expected at least 3 questions (stack, platform, auth/scope), got %d", len(sess.Questions))
	}

	tmp := t.TempDir()
	if err := SavePending(tmp, sess); err != nil {
		t.Fatalf("SavePending failed: %v", err)
	}
	loaded, err := LoadPending(tmp)
	if err != nil || loaded.ID != sess.ID {
		t.Fatalf("LoadPending failed: %v", err)
	}

	md, err := ResolveAnswers(tmp, loaded, map[string]string{
		"Q-STACK":    ".NET (C#) + SQL Server",
		"Q-PLATFORM": "Aplicación Desktop (XAML / WPF / MAUI)",
		"Q-AUTH":     "JWT con roles (Admin / Usuario)",
		"Q-SCOPE":    "Agenda, recordatorios y cancelación 24h",
	})
	if err != nil {
		t.Fatalf("ResolveAnswers failed: %v", err)
	}
	if !strings.Contains(md, ".NET (C#) + SQL Server") || !strings.Contains(md, "Confirmed Decision") {
		t.Errorf("unexpected answered markdown: %s", md)
	}
	if _, err := os.Stat(filepath.Join(tmp, "clarifications", "answered.md")); err != nil {
		t.Errorf("expected answered.md artifact on disk: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tmp, "clarifications", "pending.json")); !os.IsNotExist(err) {
		t.Errorf("expected pending.json to be removed after resolution")
	}
}

func TestAssessRequest_SpecificBrownfieldRequestProceedsDirectly(t *testing.T) {
	_, needed := AssessRequest(AssessInput{
		RequestID:    "FEAT-002",
		ProjectName:  "DH",
		Title:        "Agregar endpoint REST de cancelación con JWT",
		Description:  "En nuestra API REST en Go con autenticación JWT, agregar el endpoint POST /bookings/:id/cancel que valide 24 horas de anticipación, libere el horario en PostgreSQL y envíe notificación.",
		IsBrownfield: true,
		KnownStacks:  []string{"Go"},
	})
	if needed {
		t.Fatalf("expected clear brownfield request with stack, platform, and auth to proceed without clarification")
	}
}
