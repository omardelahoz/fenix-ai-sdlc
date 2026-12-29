package readiness

import (
	"os"
	"path/filepath"
	"testing"
)

func TestClassifyRigor_Tracks(t *testing.T) {
	deep := ClassifyRigor(RigorInput{IsBrownfield: false, Title: "Nuevo producto escolar"})
	if deep.Track != TrackDeep || deep.Threshold != 90 || !deep.AllowOpenRounds {
		t.Fatalf("expected Deep track (90%%, open rounds) for greenfield, got %+v", deep)
	}

	light := ClassifyRigor(RigorInput{IsBrownfield: true, RequestType: "bug", Title: "Corregir alineación de botón"})
	if light.Track != TrackLight || light.Threshold != 65 {
		t.Fatalf("expected Light track (65%%) for simple brownfield bug, got %+v", light)
	}

	highRiskBF := ClassifyRigor(RigorInput{IsBrownfield: true, RequestType: "bug", Title: "Corregir doble cobro en pasarela de pagos"})
	if highRiskBF.Track != TrackDeep {
		t.Fatalf("expected Deep track for payment/high-risk brownfield change, got %+v", highRiskBF)
	}

	std := ClassifyRigor(RigorInput{IsBrownfield: true, RequestType: "feature", Title: "Agregar filtro de reportes"})
	if std.Track != TrackStandard || std.Threshold != 80 {
		t.Fatalf("expected Standard track (80%%) for brownfield feature, got %+v", std)
	}
}

func TestEvaluateDefinitionDocs_BlocksSelfApprovalAndPassesIndependentReview(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "docs"), 0o755)

	matureDoc := `# MochilaApp — Especificación de Producto

## Visión y Actores
Problema: Los padres olvidan útiles escolares. Objetivo: reducir olvidos en 80%.
Roles: Padre, Estudiante, Administrador.

## Alcance
Incluye: gestión de mochilas, listas de útiles y alertas.
Fuera de alcance (Out of Scope): pagos en línea y marketplace.

## Reglas de negocio y casos borde
Regla 1: Un estudiante no puede tener listas duplicadas en el mismo periodo.
Caso borde / Error: si no hay conexión, mostrar caché local y reintentar.

## Historias y Criterios de Aceptación
Given un padre autenticado
When marca un útil como empacado
Then el progreso de la mochila se actualiza en tiempo real.

## Requisitos no funcionales e integraciones
Seguridad: OAuth2 + roles. Rendimiento: latencia < 200ms. Integración: notificaciones push.

## Stack confirmado
Backend: .NET 8 (C#), Base de datos: PostgreSQL, App móvil: Flutter.
`
	_ = os.WriteFile(filepath.Join(dir, "docs", "product-requirements.md"), []byte(matureDoc), 0o644)

	deep := ClassifyRigor(RigorInput{IsBrownfield: false, Title: "MochilaApp"})

	// 1. Author self-approval MUST FAIL (DEF-08 separation of duties)
	selfRep := EvaluateDefinitionDocs(dir, deep, 1, "product-analyst", true, false)
	if selfRep.Passed || selfRep.IndependentApproved {
		t.Fatalf("product-analyst must NOT be allowed to self-approve definition: %+v", selfRep)
	}

	// 2. Independent reviewer (solution-architect) approves -> PASS (100% >= 90%)
	indRep := EvaluateDefinitionDocs(dir, deep, 2, "solution-architect", true, false)
	if !indRep.Passed || indRep.Score != 100 || indRep.CriticalGaps != 0 {
		t.Fatalf("expected PASS (100%%, 0 critical gaps) with independent reviewer, got %+v", indRep)
	}

	// 3. Human override ("Ya es suficiente") passes even on an immature doc
	emptyDir := t.TempDir()
	ovRep := EvaluateDefinitionDocs(emptyDir, deep, 1, "", false, true)
	if !ovRep.Passed || !ovRep.HumanOverride {
		t.Fatalf("expected human override to allow proceeding, got %+v", ovRep)
	}
}

func TestReadyForIndependentReview_DoesNotDeadlockOnDEF08(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "docs"), 0o755)
	matureDoc := `# App
## Visión y Actores
Problema: gestión manual. Objetivo: reducir errores. Roles: Admin, Usuario.
## Alcance
Incluye: CRUD. Fuera de alcance: pagos.
## Reglas
Regla: no duplicados. Error / caso borde: sin red.
## Criterios de Aceptación
Given un usuario When guarda Then se persiste.
## NFR
Seguridad OAuth2, latencia < 200ms, integración correo.
## Stack
Go y PostgreSQL, aplicación web.
`
	_ = os.WriteFile(filepath.Join(dir, "docs", "product-requirements.md"), []byte(matureDoc), 0o644)

	deep := ClassifyRigor(RigorInput{IsBrownfield: false, Title: "App"})
	preAudit := EvaluateDefinitionDocs(dir, deep, 1, "", false, false)
	if preAudit.Passed {
		t.Fatalf("expected full report to wait for DEF-08 independent review, got %+v", preAudit)
	}
	if !ReadyForIndependentReview(preAudit, deep) {
		t.Fatalf("expected mature DEF-01..DEF-07 doc (90/90) to be ready for DefinitionAudit, got %+v", preAudit)
	}

	emptyDir := t.TempDir()
	immature := EvaluateDefinitionDocs(emptyDir, deep, 1, "", false, false)
	if ReadyForIndependentReview(immature, deep) {
		t.Fatalf("expected immature doc to NOT be ready for DefinitionAudit, got %+v", immature)
	}
	if len(immature.GapSummaryExcludingDEF08()) == 0 {
		t.Fatalf("expected gaps excluding DEF-08 on immature doc")
	}

	light := ClassifyRigor(RigorInput{IsBrownfield: true, RequestType: "bug", Title: "Fix button"})
	lightRep := EvaluateDefinitionDocs(dir, light, 1, "", false, false)
	if !ReadyForIndependentReview(lightRep, light) {
		t.Fatalf("expected Light track to pass ReadyForIndependentReview without DEF-08, got %+v", lightRep)
	}
}
