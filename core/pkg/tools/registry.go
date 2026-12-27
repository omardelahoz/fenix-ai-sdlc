package tools

import (
	"fmt"
	"strings"
)

// Canonical tool names exposed to autonomous agents (ADR-0023).
const (
	ToolListDir          = "list_dir"
	ToolReadFile         = "read_file"
	ToolWriteFile        = "write_file"
	ToolPatchFile        = "patch_file"
	ToolRunCommand       = "run_command"
	ToolCheckEnvironment = "check_environment"
	ToolAskUser          = "ask_user"
	ToolHandoff          = "handoff"
	ToolBoardSync        = "board_sync"
	ToolCompleteTask     = "complete_task"
)

// ToolDefinition describes a single executable capability available to an agent.
type ToolDefinition struct {
	Name        string `json:"name"`
	Category    string `json:"category"` // fs, exec, env, collab
	Description string `json:"description"`
	Parameters  string `json:"parameters"`
}

var allTools = map[string]ToolDefinition{
	ToolListDir: {
		Name:        ToolListDir,
		Category:    "fs",
		Description: "List files and folders inside the project workspace.",
		Parameters:  `{"path": "relative/dir (optional, defaults to .)"}`,
	},
	ToolReadFile: {
		Name:        ToolReadFile,
		Category:    "fs",
		Description: "Read the contents of a file inside the project workspace.",
		Parameters:  `{"path": "relative/path/to/file"}`,
	},
	ToolWriteFile: {
		Name:        ToolWriteFile,
		Category:    "fs",
		Description: "Create or overwrite a file inside the project workspace.",
		Parameters:  `{"path": "relative/path/to/file", "content": "full file content"}`,
	},
	ToolPatchFile: {
		Name:        ToolPatchFile,
		Category:    "fs",
		Description: "Replace an exact snippet inside an existing project file.",
		Parameters:  `{"path": "relative/path/to/file", "target": "exact old text", "replacement": "new text"}`,
	},
	ToolRunCommand: {
		Name:        ToolRunCommand,
		Category:    "exec",
		Description: "Run a build, test, lint, or migration command inside the project workspace (checked by ExecutionGuard).",
		Parameters:  `{"command": "binary name (e.g. go, dotnet, npm, pytest, flutter)", "args": ["test", "./..."]}`,
	},
	ToolCheckEnvironment: {
		Name:        ToolCheckEnvironment,
		Category:    "env",
		Description: "Inspect installed SDKs, runtimes, databases, and Docker on the host machine.",
		Parameters:  `{"required_stacks": ["dotnet", "postgres", "flutter"]}`,
	},
	ToolAskUser: {
		Name:        ToolAskUser,
		Category:    "collab",
		Description: "Pause execution and ask the user a clarifying question about requirements, tech stack, or missing host environment setup.",
		Parameters:  `{"question": "Clear question in user language", "options": ["Option A", "Option B"], "priority": "Critical|High|Medium"}`,
	},
	ToolHandoff: {
		Name:        ToolHandoff,
		Category:    "collab",
		Description: "Transfer or return the task to another active specialist agent when an upstream design change or another role is required.",
		Parameters:  `{"target_agent": "solution-architect|backend-developer|...", "reason": "Why the handoff is needed"}`,
	},
	ToolBoardSync: {
		Name:        ToolBoardSync,
		Category:    "collab",
		Description: "Configure Azure DevOps connection (automatically reuses local `az login` session, no PAT needed) or sync Epics, User Stories, Tasks, state transitions, and Pull Requests. Note: `create_project` is strictly reserved for `devops-engineer` — other roles must call `handoff` to `devops-engineer` if the project does not exist.",
		Parameters:  `{"op": "configure_board|create_project|create_work_item|update_state|create_pr", "organization_url": "https://dev.azure.com/org", "project": "...", "repository": "...", "type": "Epic|User Story|Task|Bug", "title": "...", "description": "...", "parent_id": "...", "id": "...", "state": "Active|Resolved|Closed", "comment": "...", "source_branch": "...", "work_item_ids": ["101"]}`,
	},
	ToolCompleteTask: {
		Name:        ToolCompleteTask,
		Category:    "collab",
		Description: "Mark the current agent task complete and trigger deterministic self-verification (build, tests, security, policies).",
		Parameters:  `{"summary": "What was built/verified", "deliverables": ["path/or/doc.md"]}`,
	},
}

// AllowedToolsForRole returns the permitted tool definitions for a given agent role or ID.
func AllowedToolsForRole(roleOrID string) []ToolDefinition {
	norm := strings.ToLower(strings.TrimSpace(roleOrID))
	order := []string{
		ToolListDir,
		ToolReadFile,
		ToolWriteFile,
		ToolPatchFile,
		ToolRunCommand,
		ToolCheckEnvironment,
		ToolAskUser,
		ToolHandoff,
		ToolBoardSync,
		ToolCompleteTask,
	}

	// Non-code planning roles do not need direct shell execution or file patching.
	if strings.Contains(norm, "analyst") || strings.Contains(norm, "product") || strings.Contains(norm, "discovery") {
		order = []string{
			ToolListDir,
			ToolReadFile,
			ToolWriteFile,
			ToolCheckEnvironment,
			ToolAskUser,
			ToolHandoff,
			ToolBoardSync,
			ToolCompleteTask,
		}
	}

	out := make([]ToolDefinition, 0, len(order))
	for _, name := range order {
		if def, ok := allTools[name]; ok {
			out = append(out, def)
		}
	}
	return out
}

// FormatToolPrompt renders the provider-agnostic JSON Action Envelope protocol for LLM prompts.
func FormatToolPrompt(defs []ToolDefinition) string {
	var b strings.Builder
	b.WriteString("## Autonomous Tool-Use Protocol (Fénix ADR-0023)\n")
	b.WriteString("Respond ONLY with a single JSON object (no surrounding prose) following this exact schema:\n")
	b.WriteString("```json\n{\"thought\": \"brief reasoning\", \"action\": \"<tool_name>\", \"params\": { ... }}\n```\n\n")
	b.WriteString("Available tools for your role:\n")
	for _, d := range defs {
		b.WriteString(fmt.Sprintf("- **%s**: %s — params: `%s`\n", d.Name, d.Description, d.Parameters))
	}
	b.WriteString("\nRules:\n")
	b.WriteString("1. Never assume missing tech stacks or missing local databases; call `check_environment` and `ask_user` if needed.\n")
	b.WriteString("2. Never claim tests passed without running `run_command` first.\n")
	b.WriteString("3. If the user references a file, folder, or resource that does not exist (e.g. `read_file` fails), call `list_dir` to check actual files and IMMEDIATELY call `ask_user` to confirm — NEVER invent or assume its contents.\n")
	b.WriteString("4. Respect strict role boundaries: if you need to create/clone repositories, provision Azure DevOps/GitHub projects, or configure CI/infra and you are NOT `devops-engineer`, IMMEDIATELY call `handoff` with `target_agent: \"devops-engineer\"` instead of attempting it yourself.\n")
	b.WriteString("5. Call `complete_task` only when all deliverables and real checks are ready.\n")
	return b.String()
}
