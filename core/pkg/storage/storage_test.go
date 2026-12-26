package storage

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStore_MultiProjectRequestsExecutionsAndApprovals(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "fenix.db")
	projA := filepath.Join(tmp, "proj-dh")
	projB := filepath.Join(tmp, "proj-info")
	_ = os.MkdirAll(projA, 0o755)
	_ = os.MkdirAll(projB, 0o755)

	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open SQLite store failed: %v", err)
	}
	defer st.Close()

	// 1. Register two independent projects in separate paths
	pA, err := st.UpsertProject("DH Platform", projA, "Main DH workspace")
	if err != nil {
		t.Fatalf("UpsertProject(A) failed: %v", err)
	}
	pB, err := st.UpsertProject("Info Portal", projB, "Info portal")
	if err != nil {
		t.Fatalf("UpsertProject(B) failed: %v", err)
	}

	projects, err := st.ListProjects()
	if err != nil || len(projects) != 2 {
		t.Fatalf("expected 2 registered projects, got %d (err=%v)", len(projects), err)
	}

	// 2. Create natural-language request & update status
	now := time.Now().UTC()
	if err := st.CreateRequest(RequestRecord{
		ID: "FEAT-001", ProjectID: pA.ID, FDLPath: filepath.Join(projA, "product.fdl"),
		Type: "feature", Title: "Cancelación de reservas", Priority: "high",
		EventName: "FeatureRequested", Status: "running", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("CreateRequest failed: %v", err)
	}
	if err := st.UpdateRequestStatus("FEAT-001", "completed"); err != nil {
		t.Fatalf("UpdateRequestStatus failed: %v", err)
	}
	reqs, err := st.ListRequests(pA.ID)
	if err != nil || len(reqs) != 1 || reqs[0].Status != "completed" {
		t.Fatalf("unexpected requests list: %+v (err=%v)", reqs, err)
	}

	// 3. Record execution & approval audit
	if err := st.RecordExecution(ExecutionRecord{
		RunID: "RUN-1", ProjectID: pA.ID, RequestID: "FEAT-001", RequestTitle: "Cancelación de reservas",
		ProjectName: pA.Name, Provider: "antigravity-cli", Status: "Completed",
		StagesTotal: 6, StagesCompleted: 6, StartedAt: now, CompletedAt: now, Duration: "12s",
	}); err != nil {
		t.Fatalf("RecordExecution failed: %v", err)
	}
	if err := st.RecordApproval(ApprovalRecord{
		ID: "APR-1", ProjectID: pA.ID, RequestID: "FEAT-001", StageName: "Review",
		Decision: "approve", Actor: "TechLead", Comment: "LGTM", Timestamp: now,
	}); err != nil {
		t.Fatalf("RecordApproval failed: %v", err)
	}

	// 4. Settings round-trip
	if err := st.SetSetting("default_provider", "antigravity-cli"); err != nil {
		t.Fatalf("SetSetting failed: %v", err)
	}
	if val, ok := st.GetSetting("default_provider"); !ok || val != "antigravity-cli" {
		t.Fatalf("unexpected setting value: %q (%v)", val, ok)
	}

	// 5. Remove project B does not delete files on disk
	if err := st.RemoveProject(pB.ID); err != nil {
		t.Fatalf("RemoveProject failed: %v", err)
	}
	if _, err := os.Stat(projB); err != nil {
		t.Fatalf("expected project directory %s to remain untouched on disk", projB)
	}
}
