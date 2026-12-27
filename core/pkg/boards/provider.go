package boards

import "context"

// Config holds connection settings for an external ALM board & repository provider (ADR-0024).
type Config struct {
	Provider        string `json:"provider"`                   // e.g. "azuredevops"
	OrganizationURL string `json:"organization_url"`           // e.g. "https://dev.azure.com/my-org"
	Project         string `json:"project"`                    // e.g. "MochilaApp"
	Repository      string `json:"repository,omitempty"`       // defaults to Project if empty
	PAT             string `json:"pat,omitempty"`              // never written to git; falls back to FENIX_AZDO_PAT
	Enabled         bool   `json:"enabled"`
}

// WorkItemRequest describes a work item to create on the board (Epic, Feature, User Story, Task, Bug).
type WorkItemRequest struct {
	Type        string   `json:"type"`
	Title       string   `json:"title"`
	Description string   `json:"description,omitempty"`
	ParentID    string   `json:"parent_id,omitempty"`
	Tags        []string `json:"tags,omitempty"`
}

// WorkItem represents a created or updated board item.
type WorkItem struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Title string `json:"title"`
	State string `json:"state"`
	URL   string `json:"url"`
}

// PullRequestRequest describes a Pull Request to open in the remote repository.
type PullRequestRequest struct {
	Title        string   `json:"title"`
	Description  string   `json:"description,omitempty"`
	SourceBranch string   `json:"source_branch"`
	TargetBranch string   `json:"target_branch,omitempty"` // defaults to "main"
	WorkItemIDs  []string `json:"work_item_ids,omitempty"`
}

// PullRequest represents an opened Pull Request.
type PullRequest struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
	URL    string `json:"url"`
}

// BoardProvider abstracts ALM board & repository PR operations across vendors (Azure DevOps, GitHub, Jira).
type BoardProvider interface {
	Name() string
	ValidateConnection(ctx context.Context) error
	CreateProject(ctx context.Context, description string) error
	CreateWorkItem(ctx context.Context, req WorkItemRequest) (*WorkItem, error)
	UpdateWorkItemState(ctx context.Context, id string, state string, comment string) error
	CreatePullRequest(ctx context.Context, req PullRequestRequest) (*PullRequest, error)
}
