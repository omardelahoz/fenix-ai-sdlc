package azuredevops

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/boards"
)

func TestAzureDevOpsClient_EndToEndMock(t *testing.T) {
	var seenAuth bool
	var seenParentLink bool
	var seenStateUpdate bool
	var seenPRWorkItems bool

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.Header.Get("Authorization"), "Basic ") {
			seenAuth = true
		}
		switch {
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/_apis/projects/"):
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"id":"proj-1","name":"MochilaApp"}`))

		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/_apis/wit/workitems/"):
			var ops []map[string]any
			_ = json.NewDecoder(r.Body).Decode(&ops)
			for _, op := range ops {
				if op["path"] == "/relations/-" {
					seenParentLink = true
				}
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"id":101,"fields":{"System.State":"New"}}`))

		case r.Method == http.MethodPatch && strings.Contains(r.URL.Path, "/_apis/wit/workitems/101"):
			seenStateUpdate = true
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"id":101,"fields":{"System.State":"Active"}}`))

		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/pullrequests"):
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if refs, ok := body["workItemRefs"].([]any); ok && len(refs) == 1 {
				seenPRWorkItems = true
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"pullRequestId":42,"title":"feat: auth","status":"active"}`))

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	cli, err := NewClient(boards.Config{
		Provider:        "azuredevops",
		OrganizationURL: ts.URL,
		Project:         "MochilaApp",
		Repository:      "MochilaApp",
		PAT:             "fake-pat-token",
		Enabled:         true,
	})
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}

	if err := cli.ValidateConnection(context.Background()); err != nil {
		t.Fatalf("ValidateConnection failed: %v", err)
	}

	wi, err := cli.CreateWorkItem(context.Background(), boards.WorkItemRequest{
		Type:        "User Story",
		Title:       "Gestión de mochila escolar",
		Description: "Permitir registrar útiles y recordatorios",
		ParentID:    "50",
		Tags:        []string{"fenix-sdlc", "mvp"},
	})
	if err != nil {
		t.Fatalf("CreateWorkItem failed: %v", err)
	}
	if wi.ID != "101" || !strings.Contains(wi.URL, "_workitems/edit/101") {
		t.Errorf("unexpected WorkItem: %+v", wi)
	}

	if err := cli.UpdateWorkItemState(context.Background(), "101", "Active", "BackendDeveloper started implementation"); err != nil {
		t.Fatalf("UpdateWorkItemState failed: %v", err)
	}

	pr, err := cli.CreatePullRequest(context.Background(), boards.PullRequestRequest{
		Title:        "feat: auth",
		Description:  "Verified by Fénix QA & Code Review",
		SourceBranch: "feat/mochila-auth",
		TargetBranch: "main",
		WorkItemIDs:  []string{"#101"},
	})
	if err != nil {
		t.Fatalf("CreatePullRequest failed: %v", err)
	}
	if pr.ID != "42" || !strings.Contains(pr.URL, "/pullrequest/42") {
		t.Errorf("unexpected PullRequest: %+v", pr)
	}

	if !seenAuth || !seenParentLink || !seenStateUpdate || !seenPRWorkItems {
		t.Errorf("missing expected API interactions: auth=%v parent=%v state=%v prWorkItems=%v",
			seenAuth, seenParentLink, seenStateUpdate, seenPRWorkItems)
	}
}

func TestAzureDevOpsClient_ReusesAzLoginBearerWithoutPAT(t *testing.T) {
	var gotAuth string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"proj-1","name":"MochilaApp"}`))
	}))
	defer ts.Close()

	cli, err := NewClient(boards.Config{
		OrganizationURL: ts.URL,
		Project:         "MochilaApp",
		Enabled:         true,
	})
	if err != nil {
		t.Fatalf("NewClient without PAT should succeed and use az login: %v", err)
	}
	cli.tokenFn = func(_ context.Context) (string, error) {
		return "mock-entra-bearer-token", nil
	}

	if err := cli.ValidateConnection(context.Background()); err != nil {
		t.Fatalf("ValidateConnection with az login bearer failed: %v", err)
	}
	if gotAuth != "Bearer mock-entra-bearer-token" {
		t.Errorf("expected Bearer token from az login, got %q", gotAuth)
	}
}
