package envcheck

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// ToolStatus reports whether a developer tool or service CLI is installed on the host.
type ToolStatus struct {
	Name      string `json:"name"`
	Binary    string `json:"binary"`
	Category  string `json:"category"` // runtime, database, container, vcs, cloud
	Available bool   `json:"available"`
	Version   string `json:"version,omitempty"`
	Path      string `json:"path,omitempty"`
}

// MissingRequirement describes a missing runtime or database needed by the requested stack.
type MissingRequirement struct {
	StackHint   string   `json:"stack_hint"`
	Requirement string   `json:"requirement"`
	Severity    string   `json:"severity"` // critical, recommended
	Suggestions []string `json:"suggestions"`
}

// PreflightReport summarizes host capabilities and any gaps against the target stack.
type PreflightReport struct {
	OS          string               `json:"os"`
	Arch        string               `json:"arch"`
	CheckedAt   time.Time            `json:"checked_at"`
	Detected    []ToolStatus         `json:"detected"`
	Missing     []MissingRequirement `json:"missing,omitempty"`
	HasBlockers bool                 `json:"has_blockers"`
	Summary     string               `json:"summary"`
}

// ProbeFunc looks up a binary and optionally returns its path and version string.
type ProbeFunc func(ctx context.Context, binary string, versionArgs []string) (path string, version string, ok bool)

type toolSpec struct {
	name        string
	binaries    []string
	versionArgs []string
	category    string
}

var defaultCatalog = []toolSpec{
	{name: "go", binaries: []string{"go"}, versionArgs: []string{"version"}, category: "runtime"},
	{name: "dotnet", binaries: []string{"dotnet"}, versionArgs: []string{"--version"}, category: "runtime"},
	{name: "node", binaries: []string{"node"}, versionArgs: []string{"--version"}, category: "runtime"},
	{name: "npm", binaries: []string{"npm"}, versionArgs: []string{"--version"}, category: "runtime"},
	{name: "pnpm", binaries: []string{"pnpm"}, versionArgs: []string{"--version"}, category: "runtime"},
	{name: "python", binaries: []string{"python", "python3"}, versionArgs: []string{"--version"}, category: "runtime"},
	{name: "flutter", binaries: []string{"flutter"}, versionArgs: []string{"--version"}, category: "runtime"},
	{name: "dart", binaries: []string{"dart"}, versionArgs: []string{"--version"}, category: "runtime"},
	{name: "java", binaries: []string{"java"}, versionArgs: []string{"-version"}, category: "runtime"},
	{name: "postgres", binaries: []string{"psql"}, versionArgs: []string{"--version"}, category: "database"},
	{name: "sqlserver", binaries: []string{"sqlcmd"}, versionArgs: []string{"-?"}, category: "database"},
	{name: "mysql", binaries: []string{"mysql"}, versionArgs: []string{"--version"}, category: "database"},
	{name: "sqlite", binaries: []string{"sqlite3"}, versionArgs: []string{"--version"}, category: "database"},
	{name: "docker", binaries: []string{"docker"}, versionArgs: []string{"--version"}, category: "container"},
	{name: "git", binaries: []string{"git"}, versionArgs: []string{"--version"}, category: "vcs"},
	{name: "az", binaries: []string{"az"}, versionArgs: []string{"version"}, category: "cloud"},
	{name: "gh", binaries: []string{"gh"}, versionArgs: []string{"--version"}, category: "vcs"},
}

// RunPreflight inspects the local host and evaluates gaps against requiredStacks.
func RunPreflight(ctx context.Context, requiredStacks []string) *PreflightReport {
	return RunPreflightWithProbe(ctx, requiredStacks, defaultProbe)
}

// RunPreflightWithProbe runs host detection using a custom probe function (ideal for tests).
func RunPreflightWithProbe(ctx context.Context, requiredStacks []string, probe ProbeFunc) *PreflightReport {
	if probe == nil {
		probe = defaultProbe
	}
	report := &PreflightReport{
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
		CheckedAt: time.Now().UTC(),
		Detected:  make([]ToolStatus, 0, len(defaultCatalog)),
	}

	available := make(map[string]bool)
	for _, spec := range defaultCatalog {
		st := ToolStatus{
			Name:     spec.name,
			Binary:   spec.binaries[0],
			Category: spec.category,
		}
		for _, bin := range spec.binaries {
			if p, v, ok := probe(ctx, bin, spec.versionArgs); ok {
				st.Binary = bin
				st.Available = true
				st.Path = p
				st.Version = v
				available[spec.name] = true
				break
			}
		}
		report.Detected = append(report.Detected, st)
	}

	report.Missing = evaluateStackRequirements(requiredStacks, available)
	for _, m := range report.Missing {
		if m.Severity == "critical" {
			report.HasBlockers = true
			break
		}
	}

	availCount := 0
	for _, d := range report.Detected {
		if d.Available {
			availCount++
		}
	}
	if len(report.Missing) == 0 {
		report.Summary = fmt.Sprintf("Entorno listo (%d herramientas detectadas en %s/%s; 0 requisitos faltantes).", availCount, report.OS, report.Arch)
	} else {
		report.Summary = fmt.Sprintf("Entorno revisado (%d herramientas detectadas; %d requisito(s) faltante(s) para el stack solicitado).", availCount, len(report.Missing))
	}
	return report
}

func evaluateStackRequirements(requiredStacks []string, available map[string]bool) []MissingRequirement {
	if len(requiredStacks) == 0 {
		return nil
	}
	joined := strings.ToLower(strings.Join(requiredStacks, " "))
	var missing []MissingRequirement
	seen := make(map[string]bool)

	addMissing := func(key, stackHint, req, severity string, suggestions []string) {
		if seen[key] {
			return
		}
		seen[key] = true
		missing = append(missing, MissingRequirement{
			StackHint:   stackHint,
			Requirement: req,
			Severity:    severity,
			Suggestions: suggestions,
		})
	}

	if (strings.Contains(joined, "dotnet") || strings.Contains(joined, ".net") || strings.Contains(joined, "c#") || strings.Contains(joined, "csharp") || strings.Contains(joined, "maui")) && !available["dotnet"] {
		addMissing("dotnet", ".NET / C#", ".NET SDK (dotnet CLI)", "critical", []string{
			"Instalar .NET SDK (https://dotnet.microsoft.com/download) y reintentar",
			"Cambiar el backend a un runtime ya disponible en esta máquina",
		})
	}
	if (strings.Contains(joined, "node") || strings.Contains(joined, "react") || strings.Contains(joined, "angular") || strings.Contains(joined, "next") || strings.Contains(joined, "vue") || strings.Contains(joined, "typescript")) && !available["node"] {
		addMissing("node", "Node.js / Frontend", "Node.js + npm", "critical", []string{
			"Instalar Node.js LTS (https://nodejs.org/) y reintentar",
			"Usar un frontend sin build Node (HTML/CSS/JS o Blazor/Razor) si prefieres no instalar Node",
		})
	}
	if (strings.Contains(joined, "flutter") || strings.Contains(joined, "dart")) && !available["flutter"] {
		addMissing("flutter", "Flutter / Mobile", "Flutter SDK (flutter CLI)", "critical", []string{
			"Instalar Flutter SDK (https://docs.flutter.dev/get-started/install)",
			"Cambiar la app móvil a PWA / React Native / .NET MAUI según SDK disponible",
		})
	}
	if (strings.Contains(joined, "python") || strings.Contains(joined, "fastapi") || strings.Contains(joined, "django") || strings.Contains(joined, "flask")) && !available["python"] {
		addMissing("python", "Python", "Python 3.11+ (python CLI)", "critical", []string{
			"Instalar Python 3 (https://www.python.org/downloads/)",
		})
	}
	if (strings.Contains(joined, "golang") || hasWord(joined, "go")) && !available["go"] {
		addMissing("go", "Go", "Go toolchain (go CLI)", "critical", []string{
			"Instalar Go (https://go.dev/dl/)",
		})
	}
	if (strings.Contains(joined, "postgres") || strings.Contains(joined, "postgresql")) && !available["postgres"] {
		sugs := []string{
			"Usar SQLite local para desarrollo y pruebas rápidas (cero instalación)",
			"Proveer una cadena de conexión externa (DATABASE_URL) de un servidor PostgreSQL existente",
		}
		if available["docker"] {
			sugs = append([]string{"Levantar PostgreSQL automáticamente con Docker (docker compose up -d postgres)"}, sugs...)
		} else {
			sugs = append(sugs, "Instalar PostgreSQL local o Docker Desktop")
		}
		addMissing("postgres", "PostgreSQL", "Servidor / cliente PostgreSQL (psql)", "critical", sugs)
	}
	if (strings.Contains(joined, "sql server") || strings.Contains(joined, "sqlserver") || strings.Contains(joined, "mssql")) && !available["sqlserver"] {
		sugs := []string{
			"Usar SQLite local para desarrollo y pruebas rápidas",
			"Proveer cadena de conexión externa a SQL Server / Azure SQL",
		}
		if available["docker"] {
			sugs = append([]string{"Levantar SQL Server en Docker (mcr.microsoft.com/mssql/server)"}, sugs...)
		}
		addMissing("sqlserver", "SQL Server", "SQL Server / sqlcmd", "critical", sugs)
	}
	if strings.Contains(joined, "docker") && !available["docker"] {
		addMissing("docker", "Docker", "Docker Engine / Docker Desktop", "recommended", []string{
			"Instalar Docker Desktop o ejecutar servicios localmente sin contenedores",
		})
	}

	return missing
}

func hasWord(text, word string) bool {
	fields := strings.FieldsFunc(text, func(r rune) bool {
		return !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9')
	})
	for _, f := range fields {
		if f == word {
			return true
		}
	}
	return false
}

func defaultProbe(ctx context.Context, binary string, versionArgs []string) (string, string, bool) {
	path, err := exec.LookPath(binary)
	if err != nil {
		return "", "", false
	}
	if len(versionArgs) == 0 {
		return path, "", true
	}
	tctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(tctx, path, versionArgs...)
	out, err := cmd.CombinedOutput()
	if err != nil && len(out) == 0 {
		return path, "", true
	}
	line := strings.TrimSpace(strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n")[0])
	if len(line) > 80 {
		line = line[:80]
	}
	return path, line, true
}

// FormatMarkdown renders a concise Markdown summary suitable for agent prompts and UI display.
func (r *PreflightReport) FormatMarkdown() string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("## Environment Preflight (%s/%s)\n\n", r.OS, r.Arch))
	b.WriteString(r.Summary + "\n\n### Herramientas disponibles\n")
	anyAvail := false
	for _, d := range r.Detected {
		if d.Available {
			anyAvail = true
			if d.Version != "" {
				b.WriteString(fmt.Sprintf("- **%s** (`%s`): %s\n", d.Name, d.Binary, d.Version))
			} else {
				b.WriteString(fmt.Sprintf("- **%s** (`%s`)\n", d.Name, d.Binary))
			}
		}
	}
	if !anyAvail {
		b.WriteString("- Ninguna herramienta estándar detectada en PATH.\n")
	}
	if len(r.Missing) > 0 {
		b.WriteString("\n### Herramientas locales no detectadas (AVISO NO BLOQUEANTE)\n")
		b.WriteString("Estas herramientas no aparecieron en PATH local, pero **NO bloquean la ejecución**: revisa `_fenix/decisions.json` y archivos de configuración del proyecto (p. ej. `DATABASE_URL`, `infoDB.txt`) por si ya existe un servidor externo, o propón instalarlas / usar una alternativa local.\n")
		for _, m := range r.Missing {
			b.WriteString(fmt.Sprintf("- **[%s] %s** (%s)\n", strings.ToUpper(m.Severity), m.Requirement, m.StackHint))
			for _, s := range m.Suggestions {
				b.WriteString(fmt.Sprintf("  - Opción: %s\n", s))
			}
		}
	}
	return b.String()
}
