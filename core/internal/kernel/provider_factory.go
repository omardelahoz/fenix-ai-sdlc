package kernel

import (
	"fmt"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
)

// ProviderFactory creates AIProvider instances based on configuration.
type ProviderFactory struct{}

// NewProviderFactory creates a new ProviderFactory.
func NewProviderFactory() *ProviderFactory {
	return &ProviderFactory{}
}

// CreateProvider creates an AIProvider based on the provider name and configuration.
func (f *ProviderFactory) CreateProvider(providerName string, config interface{}) (contracts.AIProvider, error) {
	switch providerName {
	case "claude":
		claudeConfig, ok := config.(*contracts.ClaudeConfig)
		if !ok {
			return nil, fmt.Errorf("invalid config type for claude provider")
		}
		return NewClaudeAdapter(claudeConfig), nil

	case "antigravity":
		antigravityConfig, ok := config.(*contracts.AntigravityConfig)
		if !ok {
			return nil, fmt.Errorf("invalid config type for antigravity provider")
		}
		return NewAntigravityAdapter(antigravityConfig), nil

	case "ollama":
		ollamaConfig, ok := config.(*contracts.OllamaConfig)
		if !ok {
			return nil, fmt.Errorf("invalid config type for ollama provider")
		}
		return NewOllamaAdapter(ollamaConfig), nil

	case "openai":
		openaiConfig, ok := config.(*contracts.OpenAIConfig)
		if !ok {
			return nil, fmt.Errorf("invalid config type for openai provider")
		}
		return NewOpenAIAdapter(openaiConfig), nil

	case "gemini":
		geminiConfig, ok := config.(*contracts.GeminiConfig)
		if !ok {
			return nil, fmt.Errorf("invalid config type for gemini provider")
		}
		return NewGeminiAdapter(geminiConfig), nil

	case "codex-cli":
		if cfg, ok := config.(*contracts.CLIBridgeConfig); ok && cfg != nil {
			if cfg.Binary == "" {
				return NewCodexCLIAdapter(cfg.Model), nil
			}
			return NewCLIBridgeAdapter(cfg), nil
		}
		return NewCodexCLIAdapter(""), nil

	case "claude-cli":
		if cfg, ok := config.(*contracts.CLIBridgeConfig); ok && cfg != nil {
			if cfg.Binary == "" {
				return NewClaudeCLIAdapter(cfg.Model), nil
			}
			return NewCLIBridgeAdapter(cfg), nil
		}
		return NewClaudeCLIAdapter(""), nil

	case "gemini-cli":
		if cfg, ok := config.(*contracts.CLIBridgeConfig); ok && cfg != nil {
			if cfg.Binary == "" {
				return NewGeminiCLIAdapter(cfg.Model), nil
			}
			return NewCLIBridgeAdapter(cfg), nil
		}
		return NewGeminiCLIAdapter(""), nil

	case "antigravity-cli", "agy-cli":
		if cfg, ok := config.(*contracts.CLIBridgeConfig); ok && cfg != nil {
			if cfg.Binary == "" {
				return NewAntigravityCLIAdapter(cfg.Model), nil
			}
			return NewCLIBridgeAdapter(cfg), nil
		}
		return NewAntigravityCLIAdapter(""), nil

	case "custom-cli":
		cliConfig, ok := config.(*contracts.CLIBridgeConfig)
		if !ok || cliConfig == nil {
			return nil, fmt.Errorf("invalid config type for custom-cli provider")
		}
		return NewCLIBridgeAdapter(cliConfig), nil

	default:
		return nil, fmt.Errorf("unknown provider: %s", providerName)
	}
}

// CreateProviderFromExecutionPackage creates a provider based on ExecutionPackage resources.
func (f *ProviderFactory) CreateProviderFromExecutionPackage(pkg *contracts.ExecutionPackage, configs map[string]interface{}) (contracts.AIProvider, error) {
	providerName := pkg.Resources.Provider
	
	// Get the appropriate config for this provider
	config, exists := configs[providerName]
	if !exists {
		return nil, fmt.Errorf("no configuration found for provider: %s", providerName)
	}

	return f.CreateProvider(providerName, config)
}

// ListAvailableProviders returns a list of all available providers.
func (f *ProviderFactory) ListAvailableProviders() []string {
	return []string{
		"antigravity-cli",
		"codex-cli",
		"claude-cli",
		"gemini-cli",
		"custom-cli",
		"ollama",
		"claude",
		"openai",
		"gemini",
		"antigravity",
	}
}
