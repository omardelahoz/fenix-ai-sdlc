package host

import (
	"context"
	"path/filepath"
	"sync"
	"testing"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/runtime"
)

func TestEventBus_PubSubWildcardAndJournal(t *testing.T) {
	bus := NewEventBus()

	var exactCount, wildcardCount int
	unsubExact := bus.Subscribe("ProductUpdated", func(ctx context.Context, evt Event) error {
		exactCount++
		return nil
	})
	bus.Subscribe("*", func(ctx context.Context, evt Event) error {
		wildcardCount++
		return nil
	})

	errs := bus.Publish(context.Background(), Event{Topic: "ProductUpdated", Source: "test"})
	if len(errs) != 0 {
		t.Fatalf("unexpected publish errors: %v", errs)
	}

	unsubExact()
	bus.Publish(context.Background(), Event{Topic: "ProductUpdated", Source: "test"})

	if exactCount != 1 {
		t.Errorf("exactCount = %d, want 1", exactCount)
	}
	if wildcardCount != 2 {
		t.Errorf("wildcardCount = %d, want 2", wildcardCount)
	}
	if len(bus.History()) != 2 {
		t.Errorf("History len = %d, want 2", len(bus.History()))
	}

	// Concurrent publish safety check
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			bus.Publish(context.Background(), Event{Topic: "ConcurrentEvent"})
		}()
	}
	wg.Wait()
	if len(bus.History()) != 12 {
		t.Errorf("History len after concurrent publish = %d, want 12", len(bus.History()))
	}
}

func TestCompilerHost_LoadWorkspaceAndEmitEvent(t *testing.T) {
	examplesDir := filepath.Join("..", "..", "..", "fenix-examples")
	outDir := t.TempDir()

	ch, err := NewCompilerHost(examplesDir)
	if err != nil {
		t.Fatalf("NewCompilerHost failed: %v", err)
	}

	if len(ch.Workspace.FDLFiles) != 2 || len(ch.Workspace.WDLFiles) != 2 || len(ch.Workspace.PMFFiles) != 4 {
		t.Errorf("unexpected file counts: fdl=%d wdl=%d pmf=%d",
			len(ch.Workspace.FDLFiles), len(ch.Workspace.WDLFiles), len(ch.Workspace.PMFFiles))
	}
	if ch.Workspace.VersionToken == "" {
		t.Error("expected non-empty VersionToken")
	}

	// Emit FeatureRequested -> triggers FeaturePipeline from feature-development.wdl
	reports, err := ch.Emit(context.Background(), "FeatureRequested", EmitOptions{
		OutDir:      outDir,
		GateHandler: runtime.AutoApproveGateHandler,
	})
	if err != nil {
		t.Fatalf("Emit(FeatureRequested) failed: %v", err)
	}
	if len(reports) != 1 {
		t.Fatalf("expected 1 triggered workflow report, got %d", len(reports))
	}
	if reports[0].PipelineName != "FeaturePipeline" || reports[0].Status != "Completed" {
		t.Errorf("unexpected report: pipeline=%q status=%q", reports[0].PipelineName, reports[0].Status)
	}
	if len(ch.EventBus.History()) != 1 || ch.EventBus.History()[0].Topic != "FeatureRequested" {
		t.Errorf("expected FeatureRequested in EventBus history, got %+v", ch.EventBus.History())
	}

	// Unknown event returns clear error
	if _, err := ch.Emit(context.Background(), "UnknownEvent", EmitOptions{OutDir: outDir}); err == nil {
		t.Error("expected error for unknown event")
	}
}
