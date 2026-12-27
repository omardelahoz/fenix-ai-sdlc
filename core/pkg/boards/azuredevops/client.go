package azuredevops

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/boards"
)

const apiVersion = "7.1"

// Client implements boards.BoardProvider against Azure DevOps REST API v7.1 (ADR-0024).
type Client struct {
	orgURL     string
	project    string
	repository string
	pat        string
	httpClient *http.Client
}

// NewClient constructs an Azure DevOps client from Config (falling back to FENIX_AZDO_PAT env var).
func NewClient(cfg boards.Config) (*Client, error) {
	org := strings.TrimRight(strings.TrimSpace(cfg.OrganizationURL), "/")
	proj := strings.TrimSpace(cfg.Project)
	repo := strings.TrimSpace(cfg.Repository)
	if repo == "" {
		repo = proj
	}
	pat := strings.TrimSpace(cfg.PAT)
	if pat == "" {
		pat = strings.TrimSpace(os.Getenv("FENIX_AZDO_PAT"))
	}
	if org == "" {
		return nil, fmt.Errorf("azure devops organization_url is required")
	}
	if proj == "" {
		return nil, fmt.Errorf("azure devops project is required")
	}
	if pat == "" {
		return nil, fmt.Errorf("azure devops PAT is required (configure in Settings or set FENIX_AZDO_PAT)")
	}
	return &Client{
		orgURL:     org,
		project:    proj,
		repository: repo,
		pat:        pat,
		httpClient: &http.Client{Timeout: 20 * time.Second},
	}, nil
}

func (c *Client) Name() string { return "azuredevops" }

func (c *Client) authHeader() string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(":"+c.pat))
}

func (c *Client) doRequest(ctx context.Context, method, endpoint, contentType string, body any) ([]byte, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", c.authHeader())
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("azure devops request failed: %w", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(data))
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return nil, fmt.Errorf("azure devops HTTP %d: %s", resp.StatusCode, msg)
	}
	return data, nil
}

// ValidateConnection verifies that the PAT can reach the configured Azure DevOps project.
func (c *Client) ValidateConnection(ctx context.Context) error {
	endpoint := fmt.Sprintf("%s/_apis/projects/%s?api-version=%s", c.orgURL, url.PathEscape(c.project), apiVersion)
	_, err := c.doRequest(ctx, http.MethodGet, endpoint, "", nil)
	return err
}

type patchOp struct {
	Op    string `json:"op"`
	Path  string `json:"path"`
	Value any    `json:"value"`
}

// CreateWorkItem creates an Epic, Feature, User Story, Task, or Bug in Azure Boards (optionally linked to ParentID).
func (c *Client) CreateWorkItem(ctx context.Context, req boards.WorkItemRequest) (*boards.WorkItem, error) {
	itemType := strings.TrimSpace(req.Type)
	if itemType == "" {
		itemType = "User Story"
	}
	if strings.TrimSpace(req.Title) == "" {
		return nil, fmt.Errorf("work item title is required")
	}

	ops := []patchOp{
		{Op: "add", Path: "/fields/System.Title", Value: req.Title},
	}
	if req.Description != "" {
		ops = append(ops, patchOp{Op: "add", Path: "/fields/System.Description", Value: req.Description})
	}
	if len(req.Tags) > 0 {
		ops = append(ops, patchOp{Op: "add", Path: "/fields/System.Tags", Value: strings.Join(req.Tags, "; ")})
	}
	if strings.TrimSpace(req.ParentID) != "" {
		parentURL := fmt.Sprintf("%s/%s/_apis/wit/workItems/%s", c.orgURL, url.PathEscape(c.project), url.PathEscape(strings.TrimSpace(req.ParentID)))
		ops = append(ops, patchOp{
			Op:   "add",
			Path: "/relations/-",
			Value: map[string]any{
				"rel": "System.LinkTypes.Hierarchy-Reverse",
				"url": parentURL,
			},
		})
	}

	endpoint := fmt.Sprintf("%s/%s/_apis/wit/workitems/$%s?api-version=%s",
		c.orgURL, url.PathEscape(c.project), url.PathEscape(itemType), apiVersion)

	raw, err := c.doRequest(ctx, http.MethodPost, endpoint, "application/json-patch+json", ops)
	if err != nil {
		return nil, err
	}

	var parsed struct {
		ID     int            `json:"id"`
		URL    string         `json:"url"`
		Fields map[string]any `json:"fields"`
		Links  struct {
			HTML struct {
				Href string `json:"href"`
			} `json:"html"`
		} `json:"_links"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	htmlURL := parsed.Links.HTML.Href
	if htmlURL == "" {
		htmlURL = fmt.Sprintf("%s/%s/_workitems/edit/%d", c.orgURL, url.PathEscape(c.project), parsed.ID)
	}
	state, _ := parsed.Fields["System.State"].(string)
	if state == "" {
		state = "New"
	}
	return &boards.WorkItem{
		ID:    fmt.Sprintf("%d", parsed.ID),
		Type:  itemType,
		Title: req.Title,
		State: state,
		URL:   htmlURL,
	}, nil
}

// UpdateWorkItemState transitions a Work Item state (e.g. Active, Resolved, Closed) and optionally posts a comment.
func (c *Client) UpdateWorkItemState(ctx context.Context, id string, state string, comment string) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("work item id is required")
	}
	var ops []patchOp
	if strings.TrimSpace(state) != "" {
		ops = append(ops, patchOp{Op: "add", Path: "/fields/System.State", Value: strings.TrimSpace(state)})
	}
	if strings.TrimSpace(comment) != "" {
		ops = append(ops, patchOp{Op: "add", Path: "/fields/System.History", Value: strings.TrimSpace(comment)})
	}
	if len(ops) == 0 {
		return fmt.Errorf("state or comment is required")
	}
	endpoint := fmt.Sprintf("%s/%s/_apis/wit/workitems/%s?api-version=%s",
		c.orgURL, url.PathEscape(c.project), url.PathEscape(strings.TrimSpace(id)), apiVersion)
	_, err := c.doRequest(ctx, http.MethodPatch, endpoint, "application/json-patch+json", ops)
	return err
}

// CreatePullRequest opens a Pull Request in Azure Repos linking optional Work Item IDs.
func (c *Client) CreatePullRequest(ctx context.Context, req boards.PullRequestRequest) (*boards.PullRequest, error) {
	if strings.TrimSpace(req.SourceBranch) == "" {
		return nil, fmt.Errorf("source_branch is required")
	}
	target := strings.TrimSpace(req.TargetBranch)
	if target == "" {
		target = "main"
	}
	srcRef := req.SourceBranch
	if !strings.HasPrefix(srcRef, "refs/heads/") {
		srcRef = "refs/heads/" + strings.TrimPrefix(srcRef, "/")
	}
	tgtRef := target
	if !strings.HasPrefix(tgtRef, "refs/heads/") {
		tgtRef = "refs/heads/" + strings.TrimPrefix(tgtRef, "/")
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "Fénix AI SDLC: " + req.SourceBranch
	}

	payload := map[string]any{
		"sourceRefName": srcRef,
		"targetRefName": tgtRef,
		"title":         title,
		"description":   req.Description,
	}
	if len(req.WorkItemIDs) > 0 {
		refs := make([]map[string]string, 0, len(req.WorkItemIDs))
		for _, id := range req.WorkItemIDs {
			if clean := strings.TrimSpace(strings.TrimPrefix(id, "#")); clean != "" {
				refs = append(refs, map[string]string{"id": clean})
			}
		}
		if len(refs) > 0 {
			payload["workItemRefs"] = refs
		}
	}

	endpoint := fmt.Sprintf("%s/%s/_apis/git/repositories/%s/pullrequests?api-version=%s",
		c.orgURL, url.PathEscape(c.project), url.PathEscape(c.repository), apiVersion)
	raw, err := c.doRequest(ctx, http.MethodPost, endpoint, "application/json", payload)
	if err != nil {
		return nil, err
	}

	var parsed struct {
		PullRequestID int    `json:"pullRequestId"`
		Title         string `json:"title"`
		Status        string `json:"status"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	prURL := fmt.Sprintf("%s/%s/_git/%s/pullrequest/%d", c.orgURL, url.PathEscape(c.project), url.PathEscape(c.repository), parsed.PullRequestID)
	return &boards.PullRequest{
		ID:     fmt.Sprintf("%d", parsed.PullRequestID),
		Title:  parsed.Title,
		Status: parsed.Status,
		URL:    prURL,
	}, nil
}
