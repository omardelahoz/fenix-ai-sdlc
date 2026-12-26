package runtime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/omardelahoz/fenix-ai-sdlc/core/internal/parser/grammar"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/ir"
	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/kernel"
)

type funcProcessor struct {
	name string
	fn   func(ctx context.Context, input ProcessorInput) (*ProcessorOutput, error)
}

func (f *funcProcessor) Name() string    { return f.name }
func (f *funcProcessor) Version() string { return "1.0.0" }
func (f *funcProcessor) Process(ctx context.Context, input ProcessorInput) (*ProcessorOutput, error) {
	return f.fn(ctx, input)
}

func TestRunWDL_FeatureDevelopmentEndToEnd(t *testing.T) {
	wdlPath := filepath.Join("..", "..", "..", "fenix-examples", "wdl", "feature-development.wdl")
	fdlPath := filepath.Join("..", "..", "..", "fenix-examples", "fdl", "todo-app.fdl")
	outDir := t.TempDir()

	report, err := RunWDL(context.Background(), WDLRunOptions{
		WDLPath:     wdlPath,
		FDLPath:     fdlPath,
		OutDir:      outDir,
		GateHandler: AutoApproveGateHandler,
	})
	if err != nil {
		t.Fatalf("RunWDL failed: %v", err)
	}

	if report.Status != "Completed" {
		t.Errorf("Status = %q, want Completed", report.Status)
	}
	if len(report.Stages) != 6 {
		t.Fatalf("expected 6 stages, got %d", len(report.Stages))
	}

	// Verify topological order matches depends chain
	expectedOrder := []string{"Analysis", "Design", "Implementation", "Testing", "Review", "Deployment"}
	for i, want := range expectedOrder {
		if report.Stages[i].StageName != want {
			t.Errorf("stage[%d] = %q, want %q", i, report.Stages[i].StageName, want)
		}
	}

	// Implementation stage must run fanout with 2 processors
	if report.Stages[2].FanoutStrategy != "wait-all" || len(report.Stages[2].Processors) != 2 {
		t.Errorf("unexpected Implementation fanout: %+v", report.Stages[2])
	}

	// Review stage must have approved gate
	if report.Stages[4].Gate == nil || !report.Stages[4].Gate.Approved {
		t.Errorf("expected approved gate on Review stage, got %+v", report.Stages[4].Gate)
	}

	if _, err := os.Stat(report.ArtifactPath); err != nil {
		t.Errorf("expected workflow-run.json at %s: %v", report.ArtifactPath, err)
	}
}

func TestRunWDL_StandardSaaSDevelopment_EventSelectionAndGateSuspend(t *testing.T) {
	wdlPath := filepath.Join("..", "..", "..", "fenix-examples", "wdl", "standard-saas-development.wdl")
	outDir := t.TempDir()

	// Running MainSaaSPipeline with SuspendOnGateHandler should suspend at Architecture gate (stage 3)
	report, err := RunWDL(context.Background(), WDLRunOptions{
		WDLPath:     wdlPath,
		EventName:   "ProductUpdated",
		OutDir:      outDir,
		GateHandler: SuspendOnGateHandler,
	})
	if err != nil {
		t.Fatalf("RunWDL failed: %v", err)
	}

	if report.PipelineName != "MainSaaSPipeline" {
		t.Errorf("PipelineName = %q, want MainSaaSPipeline", report.PipelineName)
	}
	if report.Status != "Suspended" {
		t.Errorf("Status = %q, want Suspended", report.Status)
	}
	if len(report.Stages) != 3 || report.Stages[2].StageName != "Architecture" {
		t.Fatalf("expected execution to suspend at stage 3 (Architecture), got %d stages", len(report.Stages))
	}
}

func TestWDLEngine_FanoutStrategiesAndRetry(t *testing.T) {
	k := kernel.NewKernel()
	if err := k.Initialize(context.Background()); err != nil {
		t.Fatalf("kernel init failed: %v", err)
	}
	defer k.Shutdown(context.Background())

	t.Run("quorum succeeds when 2 of 3 pass", func(t *testing.T) {
		reg := NewProcessorRegistry(k, nil)
		reg.Register("P1", &funcProcessor{name: "P1", fn: func(ctx context.Context, input ProcessorInput) (*ProcessorOutput, error) {
			return &ProcessorOutput{Artifact: &ir.EngineeringArtifact{ID: "art_p1"}}, nil
		}})
		reg.Register("P2", &funcProcessor{name: "P2", fn: func(ctx context.Context, input ProcessorInput) (*ProcessorOutput, error) {
			return &ProcessorOutput{Artifact: &ir.EngineeringArtifact{ID: "art_p2"}}, nil
		}})
		reg.Register("P3", &funcProcessor{name: "P3", fn: func(ctx context.Context, input ProcessorInput) (*ProcessorOutput, error) {
			return nil, errors.New("p3 failed")
		}})

		pipe := &grammar.PipelineNode{
			Name: "QuorumPipe",
			Stages: []*grammar.StageNode{{
				Name: "QA",
				Fanout: &grammar.FanoutNode{
					Strategy: "quorum",
					Minimum:  "2",
					Processors: []*grammar.ProcessorNode{
						{Name: "P1"}, {Name: "P2"}, {Name: "P3"},
					},
				},
			}},
		}

		engine := NewWDLEngine(k, reg, AutoApproveGateHandler)
		rep, err := engine.ExecutePipeline(context.Background(), "TestWF", pipe, ProcessorInput{})
		if err != nil {
			t.Fatalf("expected quorum to succeed, got error: %v", err)
		}
		if rep.Status != "Completed" {
			t.Errorf("Status = %q, want Completed", rep.Status)
		}
	})

	t.Run("wait-first cancels slower processor", func(t *testing.T) {
		reg := NewProcessorRegistry(k, nil)
		var slowCancelled atomic.Bool

		reg.Register("Fast", &funcProcessor{name: "Fast", fn: func(ctx context.Context, input ProcessorInput) (*ProcessorOutput, error) {
			return &ProcessorOutput{Artifact: &ir.EngineeringArtifact{ID: "art_fast"}}, nil
		}})
		reg.Register("Slow", &funcProcessor{name: "Slow", fn: func(ctx context.Context, input ProcessorInput) (*ProcessorOutput, error) {
			select {
			case <-ctx.Done():
				slowCancelled.Store(true)
				return nil, ctx.Err()
			case <-time.After(2 * time.Second):
				return &ProcessorOutput{Artifact: &ir.EngineeringArtifact{ID: "art_slow"}}, nil
			}
		}})

		pipe := &grammar.PipelineNode{
			Name: "RacePipe",
			Stages: []*grammar.StageNode{{
				Name: "Race",
				Fanout: &grammar.FanoutNode{
					Strategy:   "wait-first",
					Processors: []*grammar.ProcessorNode{{Name: "Fast"}, {Name: "Slow"}},
				},
			}},
		}

		start := time.Now()
		engine := NewWDLEngine(k, reg, AutoApproveGateHandler)
		rep, err := engine.ExecutePipeline(context.Background(), "TestWF", pipe, ProcessorInput{})
		elapsed := time.Since(start)
		if err != nil {
			t.Fatalf("wait-first failed: %v", err)
		}
		if rep.Status != "Completed" {
			t.Errorf("Status = %q, want Completed", rep.Status)
		}
		if elapsed > 500*time.Millisecond {
			t.Errorf("wait-first took %v; expected fast return after cancelling slow processor", elapsed)
		}
		slowRec := rep.Stages[0].Processors[1]
		if !slowCancelled.Load() && slowRec.Error != context.Canceled.Error() {
			t.Errorf("expected slower processor to be cancelled, got slowCancelled=%v rec=%+v", slowCancelled.Load(), slowRec)
		}
	})

	t.Run("retry policy retries flaky processor", func(t *testing.T) {
		reg := NewProcessorRegistry(k, nil)
		var calls atomic.Int32
		reg.Register("Flaky", &funcProcessor{name: "Flaky", fn: func(ctx context.Context, input ProcessorInput) (*ProcessorOutput, error) {
			if calls.Add(1) < 3 {
				return nil, errors.New("transient error")
			}
			return &ProcessorOutput{Artifact: &ir.EngineeringArtifact{ID: "art_ok"}}, nil
		}})

		pipe := &grammar.PipelineNode{
			Name: "RetryPipe",
			Stages: []*grammar.StageNode{{
				Name: "Work",
				Processor: &grammar.ProcessorNode{
					Name:   "Flaky",
					Policy: &grammar.PolicyNode{Retry: &grammar.RetryPolicyNode{Attempts: "3"}},
				},
			}},
		}

		engine := NewWDLEngine(k, reg, AutoApproveGateHandler)
		rep, err := engine.ExecutePipeline(context.Background(), "TestWF", pipe, ProcessorInput{})
		if err != nil {
			t.Fatalf("expected retry to succeed on 3rd attempt, got %v", err)
		}
		if rep.Stages[0].Processors[0].Attempts != 3 {
			t.Errorf("Attempts = %d, want 3", rep.Stages[0].Processors[0].Attempts)
		}
	})
}
