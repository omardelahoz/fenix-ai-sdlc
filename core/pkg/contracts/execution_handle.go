package contracts

import (
	"sync"
	"time"
)

// ExecutionResult holds the output produced by executing an ExecutionPackage.
type ExecutionResult struct {
	Output     string
	Model      string
	TokenCount int
	Metadata   map[string]interface{}
}

// ExecutionHandle tracks the live, mutable state of a running ExecutionPackage.
// This lives in RAM and is owned by the ExecutionManager.
// The ExecutionPackage is immutable; the ExecutionHandle tracks the runtime state.
type ExecutionHandle struct {
	mu                sync.Mutex
	cancelCh          chan struct{}
	cancelClosed      bool
	PackageID         string
	CurrentVersion    string
	Attempt           int
	StartedAt         time.Time
	EndedAt           time.Time
	Duration          time.Duration
	CurrentPhase      string // Pending, Discover, Executing, Validating, Completed
	Status            string // Running, Suspended, Faulted
	WorkerNode        string
	ProviderLatency   time.Duration
	CacheHit          bool
	Result            *ExecutionResult
	Errors            []error // Runtime faults, validation failures
	CancellationToken <-chan struct{}
}

// NewExecutionHandle creates a new ExecutionHandle for a given ExecutionPackage.
func NewExecutionHandle(pkg *ExecutionPackage) *ExecutionHandle {
	ch := make(chan struct{})
	return &ExecutionHandle{
		cancelCh:          ch,
		PackageID:         pkg.Metadata.ID,
		CurrentVersion:    pkg.Metadata.Version,
		Attempt:           1,
		StartedAt:         time.Now(),
		CurrentPhase:      "Pending",
		Status:            "Running",
		CancellationToken: ch,
	}
}

func (h *ExecutionHandle) closeCancelLocked() {
	if h.cancelCh != nil && !h.cancelClosed {
		close(h.cancelCh)
		h.cancelClosed = true
	}
}

// MarkCompleted marks the execution as completed.
func (h *ExecutionHandle) MarkCompleted() {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.Status = "Completed"
	h.CurrentPhase = "Completed"
	h.EndedAt = time.Now()
	h.Duration = h.EndedAt.Sub(h.StartedAt)
	if h.Duration == 0 {
		h.Duration = time.Nanosecond
	}
	h.closeCancelLocked()
}

// MarkFaulted marks the execution as faulted with an error.
func (h *ExecutionHandle) MarkFaulted(err error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.Status = "Faulted"
	h.CurrentPhase = "Faulted"
	h.Errors = append(h.Errors, err)
	h.EndedAt = time.Now()
	h.Duration = h.EndedAt.Sub(h.StartedAt)
	h.closeCancelLocked()
}

// MarkSuspended marks the execution as suspended.
func (h *ExecutionHandle) MarkSuspended() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.Status = "Suspended"
}

// MarkResumed marks the execution as resumed from suspension.
func (h *ExecutionHandle) MarkResumed() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.Status = "Running"
}

// Cancel cancels the execution by closing the cancellation channel.
func (h *ExecutionHandle) Cancel() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closeCancelLocked()
}

// IncrementAttempt increments the attempt counter for retries.
func (h *ExecutionHandle) IncrementAttempt() {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.Attempt++
	h.StartedAt = time.Now()
	h.Status = "Running"
	h.CurrentPhase = "Executing"
	ch := make(chan struct{})
	h.cancelCh = ch
	h.cancelClosed = false
	h.CancellationToken = ch
}

// SetPhase updates the current phase of execution.
func (h *ExecutionHandle) SetPhase(phase string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.CurrentPhase = phase
}

// SetResult stores the execution result on the handle.
func (h *ExecutionHandle) SetResult(res *ExecutionResult) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.Result = res
}

// AddError adds an error to the handle.
func (h *ExecutionHandle) AddError(err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.Errors = append(h.Errors, err)
}

// IsCompleted returns true if the execution is completed.
func (h *ExecutionHandle) IsCompleted() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.Status == "Completed"
}

// IsFaulted returns true if the execution is faulted.
func (h *ExecutionHandle) IsFaulted() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.Status == "Faulted"
}

// IsRunning returns true if the execution is currently running.
func (h *ExecutionHandle) IsRunning() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.Status == "Running"
}

// IsSuspended returns true if the execution is suspended.
func (h *ExecutionHandle) IsSuspended() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.Status == "Suspended"
}
