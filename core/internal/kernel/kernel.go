package kernel

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/contracts"
)

// TaskExecutor executes an ExecutionPackage and returns an ExecutionResult.
type TaskExecutor func(ctx context.Context, pkg *contracts.ExecutionPackage) (*contracts.ExecutionResult, error)

// FenixKernel is the implementation of the Kernel interface.
type FenixKernel struct {
	mu             sync.RWMutex
	state          contracts.KernelState
	executionMgr   contracts.ExecutionManager
	memoryMgr      contracts.MemoryManager
	stateMachine   contracts.StateMachine
	executor       TaskExecutor
	handles        map[string]*contracts.ExecutionHandle
	shutdownCtx    context.CancelFunc
	stateCallbacks []func(from, to contracts.KernelState)
}

// SetExecutor registers a TaskExecutor to run ExecutionPackages during Execute.
func (k *FenixKernel) SetExecutor(exec TaskExecutor) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.executor = exec
}

// NewKernel creates a new FenixKernel instance.
func NewKernel() *FenixKernel {
	return &FenixKernel{
		state:        contracts.StateUninitialized,
		stateMachine: NewStateMachine(contracts.StateUninitialized),
		handles:      make(map[string]*contracts.ExecutionHandle),
	}
}

// Initialize initializes the Kernel and transitions to Running state.
func (k *FenixKernel) Initialize(ctx context.Context) error {
	k.mu.Lock()
	defer k.mu.Unlock()

	if k.state != contracts.StateUninitialized {
		return fmt.Errorf("kernel already initialized, current state: %s", k.state)
	}

	// Transition to Initializing
	if err := k.transition(contracts.StateInitializing); err != nil {
		return err
	}

	// Initialize subsystems
	k.executionMgr = NewExecutionManager()
	k.memoryMgr = NewMemoryManager()

	// Transition to Running
	if err := k.transition(contracts.StateRunning); err != nil {
		return err
	}

	return nil
}

// Shutdown gracefully shuts down the Kernel.
func (k *FenixKernel) Shutdown(ctx context.Context) error {
	k.mu.Lock()
	defer k.mu.Unlock()

	if k.state == contracts.StateShutdown {
		return nil
	}

	// Transition to ShuttingDown
	if err := k.transition(contracts.StateShuttingDown); err != nil {
		return err
	}

	// Cancel all running executions
	for _, handle := range k.handles {
		if handle.IsRunning() {
			handle.Cancel()
		}
	}

	// Cleanup execution manager
	if k.executionMgr != nil {
		k.executionMgr.Cleanup(ctx)
	}

	// Transition to Shutdown
	if err := k.transition(contracts.StateShutdown); err != nil {
		return err
	}

	return nil
}

// Execute executes an ExecutionPackage using the kernel's configured executor.
func (k *FenixKernel) Execute(ctx context.Context, pkg *contracts.ExecutionPackage) (*contracts.ExecutionHandle, error) {
	k.mu.RLock()
	exec := k.executor
	k.mu.RUnlock()
	return k.ExecuteWith(ctx, pkg, exec)
}

// ExecuteWith executes an ExecutionPackage using a package-specific TaskExecutor,
// allowing safe concurrent fan-out executions through the same Kernel instance.
func (k *FenixKernel) ExecuteWith(ctx context.Context, pkg *contracts.ExecutionPackage, exec TaskExecutor) (*contracts.ExecutionHandle, error) {
	k.mu.Lock()
	if k.state != contracts.StateRunning {
		state := k.state
		k.mu.Unlock()
		return nil, fmt.Errorf("kernel not in running state, current state: %s", state)
	}

	// Validate the package
	if err := pkg.Validate(); err != nil {
		k.mu.Unlock()
		return nil, fmt.Errorf("package validation failed: %w", err)
	}

	// Create execution handle
	handle, err := k.executionMgr.CreateHandle(pkg)
	if err != nil {
		k.mu.Unlock()
		return nil, fmt.Errorf("failed to create execution handle: %w", err)
	}

	// Store handle before releasing the lock
	k.handles[pkg.Metadata.ID] = handle
	k.mu.Unlock()

	if exec != nil {
		handle.SetPhase("Executing")
		start := time.Now()
		res, execErr := exec(ctx, pkg)
		handle.ProviderLatency = time.Since(start)
		if execErr != nil {
			handle.MarkFaulted(execErr)
			return handle, execErr
		}
		handle.SetResult(res)
	}

	handle.MarkCompleted()
	return handle, nil
}

// Cancel cancels an execution by package ID.
func (k *FenixKernel) Cancel(ctx context.Context, packageID string) error {
	k.mu.Lock()
	defer k.mu.Unlock()

	handle, exists := k.handles[packageID]
	if !exists {
		return fmt.Errorf("execution handle not found for package ID: %s", packageID)
	}

	handle.Cancel()
	return nil
}

// GetHandle retrieves an ExecutionHandle by package ID.
func (k *FenixKernel) GetHandle(packageID string) (*contracts.ExecutionHandle, error) {
	k.mu.RLock()
	defer k.mu.RUnlock()

	handle, exists := k.handles[packageID]
	if !exists {
		return nil, fmt.Errorf("execution handle not found for package ID: %s", packageID)
	}

	return handle, nil
}

// ListHandles returns all active ExecutionHandles.
func (k *FenixKernel) ListHandles() []*contracts.ExecutionHandle {
	k.mu.RLock()
	defer k.mu.RUnlock()

	handles := make([]*contracts.ExecutionHandle, 0, len(k.handles))
	for _, handle := range k.handles {
		handles = append(handles, handle)
	}

	return handles
}

// State returns the current Kernel state.
func (k *FenixKernel) State() contracts.KernelState {
	k.mu.RLock()
	defer k.mu.RUnlock()

	return k.state
}

// transition performs a state transition through the StateMachine and notifies callbacks.
func (k *FenixKernel) transition(to contracts.KernelState) error {
	from := k.state
	if k.stateMachine != nil {
		if err := k.stateMachine.Transition(to); err != nil {
			return err
		}
	}
	k.state = to

	// Notify callbacks
	for _, callback := range k.stateCallbacks {
		callback(from, to)
	}
	return nil
}

// OnTransition registers a callback for state transitions.
func (k *FenixKernel) OnTransition(callback func(from, to contracts.KernelState)) {
	k.mu.Lock()
	defer k.mu.Unlock()

	k.stateCallbacks = append(k.stateCallbacks, callback)
}
