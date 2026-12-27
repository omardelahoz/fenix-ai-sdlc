# ADR 0024: Azure DevOps Boards & Repos Integration

## Status
Accepted (Implementation Roadmap — Phase 4)

## Context
In enterprise SDLC workflows, engineering work does not live only in local files: product managers, tech leads, and developers track Epics, User Stories, Tasks, and Pull Requests in **Azure DevOps** (and potentially GitHub Projects or Jira in other organizations).

While `ExecutionGuard` (`ADR-0022`) already defines the `board_ops` and `git_push_and_pr` permission tiers, Fénix requires a clean, decoupled integration layer so agents can manage the backlog and Pull Requests directly as part of the self-managing SDLC lifecycle.

## Decision

### 1. Decoupled `BoardProvider` Interface (`core/pkg/boards`)
All work-item and repository-PR operations are abstracted behind a provider-agnostic interface so Azure DevOps is implemented first without locking Fénix to a single ALM vendor:

```go
type BoardProvider interface {
    Name() string
    ValidateConnection(ctx context.Context) error
    CreateWorkItem(ctx context.Context, req WorkItemRequest) (*WorkItem, error)
    UpdateWorkItemState(ctx context.Context, id string, state string, comment string) error
    LinkWorkItems(ctx context.Context, parentID, childID string) error
    CreatePullRequest(ctx context.Context, req PullRequestRequest) (*PullRequest, error)
}
```

### 2. Azure DevOps Implementation (`core/pkg/boards/azuredevops`)
- **Primary Transport:** Azure DevOps REST API v7.1 authenticated via Personal Access Token (PAT) supplied through `FENIX_AZDO_PAT` (environment variable) or per-project secure settings, requiring zero external CLI dependencies.
- **Optional CLI Detection:** Detects `az devops` if installed on the host for teams using Azure AD interactive login.
- **Lifecycle Synchronization:**
  1. **Requirements Completed:** `product-analyst` creates or updates the hierarchy **Epic → User Stories → Tasks** in Azure Boards and stores their IDs in Fénix's SQLite database (`work_items` mapping).
  2. **Stage Execution:** When an agent starts a task, its linked Work Item transitions to `Active`; when QA & Code Review pass, it transitions to `Resolved` with a summary of verified evidence.
  3. **Delivery / PR:** `devops-engineer` pushes the isolated working branch (never directly to `main`, enforced by `ExecutionGuard` Tier-1) and opens a Pull Request in **Azure Repos** linking the corresponding Work Item IDs (`#123`).

### 3. Security & Governance
- Every board mutation and PR creation is evaluated by `ExecutionGuard` (`board_ops`, `git_push_and_pr`).
- PATs are **never** written to Git-tracked files, logs, or Markdown artifacts (`SecretsScanValidator` actively blocks accidental leakage).

## Consequences
- **Positive:** Seamless traceability from natural-language request → Azure Boards Epic/Story/Task → verified code & tests → Azure Repos Pull Request.
- **Negative:** Requires valid Azure DevOps organization URL, project name, and PAT scopes (`Work Items: Read & Write`, `Code: Read & Write`) configured per project.
