package config

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// CustomCLISettings configures a user-defined subscription CLI in fenix.json.
type CustomCLISettings struct {
	Binary    string   `json:"binary,omitempty"`
	Args      []string `json:"args,omitempty"`
	ModelFlag string   `json:"model_flag,omitempty"`
}

// Config stores Fénix project or user-level provider defaults (ADR-0018).
type Config struct {
	DefaultProvider string            `json:"default_provider,omitempty"`
	DefaultModel    string            `json:"default_model,omitempty"`
	CustomCLI       CustomCLISettings `json:"custom_cli,omitempty"`
}

// ProviderStatus describes a provider's authentication mode and local availability.
type ProviderStatus struct {
	Name      string
	Mode      string // subscription-cli, local, api-key, dry-run
	Available bool
	Detail    string
}

// ProjectConfigPath returns the project-level config path (./fenix.json).
func ProjectConfigPath() string {
	return "fenix.json"
}

// UserConfigPath returns the user-level config path (~/.fenix/config.json).
func UserConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".fenix", "config.json"), nil
}

// Load reads configuration with precedence: project (./fenix.json) over user (~/.fenix/config.json).
func Load() (*Config, string) {
	if cfg, err := LoadFile(ProjectConfigPath()); err == nil {
		return cfg, ProjectConfigPath()
	}
	if userPath, err := UserConfigPath(); err == nil {
		if cfg, loadErr := LoadFile(userPath); loadErr == nil {
			return cfg, userPath
		}
	}
	return &Config{DefaultProvider: "dry-run"}, ""
}

// LoadFile reads a Config from a specific JSON path.
func LoadFile(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("invalid config %s: %w", path, err)
	}
	return &cfg, nil
}

// SaveFile writes a Config as formatted JSON, creating parent directories if needed.
func SaveFile(path string, cfg *Config) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// ResolveProviderName applies ADR-0018 precedence: flag -> project config -> user config -> dry-run.
func ResolveProviderName(flagProvider, flagModel string) (providerName, model, source string) {
	cfg, cfgSource := Load()
	if flagProvider != "" {
		m := flagModel
		if m == "" && flagProvider == cfg.DefaultProvider {
			m = cfg.DefaultModel
		}
		return flagProvider, m, "flag"
	}
	if cfg.DefaultProvider != "" && cfgSource != "" {
		m := flagModel
		if m == "" {
			m = cfg.DefaultModel
		}
		return cfg.DefaultProvider, m, cfgSource
	}
	return "dry-run", flagModel, "default"
}

// DetectProviders inspects local PATH and environment variables to report which
// subscription CLIs, local runtimes, and API-key providers are ready to use.
func DetectProviders() []ProviderStatus {
	return []ProviderStatus{
		detectBinary("antigravity-cli", "subscription-cli", "agy", "Google Antigravity CLI (agy login)"),
		detectBinary("codex-cli", "subscription-cli", "codex", "ChatGPT Plus/Pro (codex login)"),
		detectBinary("claude-cli", "subscription-cli", "claude", "Claude Pro/Max (claude login)"),
		detectBinary("gemini-cli", "subscription-cli", "gemini", "Google / Gemini CLI (gemini)"),
		detectBinary("ollama", "local", "ollama", "Local LLMs (http://localhost:11434)"),
		detectEnvKey("claude", "api-key", "ANTHROPIC_API_KEY"),
		detectEnvKey("openai", "api-key", "OPENAI_API_KEY"),
		detectEnvKey("gemini", "api-key", "GEMINI_API_KEY"),
		{Name: "dry-run", Mode: "dry-run", Available: true, Detail: "Offline deterministic synthesis"},
	}
}

func detectBinary(name, mode, binary, desc string) ProviderStatus {
	path, err := exec.LookPath(binary)
	if err != nil {
		return ProviderStatus{
			Name:      name,
			Mode:      mode,
			Available: false,
			Detail:    fmt.Sprintf("%s — binary %q not in PATH", desc, binary),
		}
	}
	return ProviderStatus{
		Name:      name,
		Mode:      mode,
		Available: true,
		Detail:    fmt.Sprintf("%s (%s)", desc, path),
	}
}

func detectEnvKey(name, mode, envVar string) ProviderStatus {
	if os.Getenv(envVar) != "" {
		return ProviderStatus{
			Name:      name,
			Mode:      mode,
			Available: true,
			Detail:    fmt.Sprintf("%s is set", envVar),
		}
	}
	return ProviderStatus{
		Name:      name,
		Mode:      mode,
		Available: false,
		Detail:    fmt.Sprintf("%s not set", envVar),
	}
}
