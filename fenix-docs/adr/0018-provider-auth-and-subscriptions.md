# ADR-0018: Provider Authentication & Subscription Execution Model

- **Status:** Accepted
- **Date:** 2026-12-26
- **Deciders:** Fénix Core Architecture

## Context

Fénix compiles declarative DSLs (`FDL`, `WDL`, `PMF`) into a normalized `EngineeringIR` and dispatches `ExecutionPackage` workloads through the `FenixKernel` to an `AIProvider`.

Initially, Fénix only supported HTTP API-key adapters (`claude`, `openai`, `gemini`) and local `ollama`. However, most engineers using Fénix locally already pay for consumer or workspace AI subscriptions (ChatGPT Plus/Pro, Claude Pro/Max, Google Workspace / Gemini Code Assist) and do not want to manage or pay separately for per-token API keys during daily local development.

Direct REST APIs do not accept consumer subscription sessions, and scraping web apps or extracting browser cookies is fragile and violates provider Terms of Service.

## Decision

Fénix adopts a **4-Mode Provider Transport & Authentication Model**, all unified behind the existing `contracts.AIProvider` interface (zero changes to Kernel, IR, Processors, or WDL Engine):

| Mode | Providers | Authentication | Intended Use |
|------|-----------|----------------|--------------|
| **`subscription-cli`** | `antigravity-cli`, `codex-cli`, `claude-cli`, `gemini-cli`, `custom-cli` | Official CLI OAuth/subscription session (`agy login`, `codex login`, `claude login`, `gemini`) | Daily local development using existing AI subscriptions |
| **`local`** | `ollama` | None (localhost) | Free, private, offline execution |
| **`api-key`** | `claude`, `openai`, `gemini`, `antigravity` | Environment variables (`ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, `GEMINI_API_KEY`) | CI/CD, servers, headless automation |
| **`dry-run`** | `dry-run` | None (deterministic) | Automated tests and validation without an LLM |

### CLI Bridge Architecture (`CLIBridgeAdapter`)

1. `CLIBridgeAdapter` (`core/internal/kernel/cli_bridge_adapter.go`) invokes the official CLI subprocess via `exec.CommandContext(ctx, binary, args...)`.
2. The structured prompt (`SystemMessage` + normalized `EngineeringIR` JSON) is piped via **`stdin`** to avoid OS command-line length limits (especially on Windows).
3. Responses are read from `stdout` (supporting both blocking `Chat` and line-by-line `Stream`).
4. If the subprocess fails, Fénix surfaces `stderr` along with the provider's official login command hint (e.g., `codex login`, `claude login`).
5. **Security & Compliance Rule:** Fénix NEVER reads browser cookies, scrapes web UIs, or intercepts private session tokens. Authentication is delegated 100% to the official CLI installed by the user.

### Built-in Presets

- **`antigravity-cli`** (alias `agy-cli`): `agy -p --disable-slash-commands --output-format text` (optional `--model <model>`) — Google Antigravity
- **`codex-cli`**: `codex exec -` (optional `--model <model>`) — ChatGPT Plus/Pro
- **`claude-cli`**: `claude -p` (optional `--model <model>`) — Claude Pro/Max
- **`gemini-cli`**: `gemini -p ""` (optional `-m <model>`) — Google / Gemini CLI
- **`custom-cli`**: configurable `binary`, `args`, `model_flag` in `fenix.json` or `~/.fenix/config.json` (supports any future CLI without modifying Go code).

### Provider Resolution Precedence

1. Explicit CLI flag `--provider <name>`
2. Project configuration `./fenix.json`
3. User configuration `~/.fenix/config.json`
4. Safe fallback `dry-run`

Users can inspect locally installed subscription CLIs and set defaults via:

```bash
fenix providers
fenix providers use codex-cli --global
```

## Consequences

### Positive
- Engineers can run real Fénix pipelines immediately using existing AI subscriptions without API keys.
- Switching between local subscription (`codex-cli`) and CI API key (`openai`) requires zero changes to `.fdl`, `.wdl`, or `.pmf` files.
- Future CLIs (`agy`, new coding assistants) plug in declaratively via `custom-cli`.

### Negative / Trade-offs
- Subprocess invocation has slightly higher startup overhead than persistent HTTP connections, and token counts are estimated from payload size when the CLI does not emit structured usage metadata.
- Users must have the chosen official CLI installed and authenticated once on their machine.
