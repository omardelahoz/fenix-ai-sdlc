package kernel

import (
	internalKernel "github.com/omardelahoz/fenix-ai-sdlc/core/internal/kernel"
)

// FenixKernel is the public facade for the Fénix Kernel implementation.
type FenixKernel = internalKernel.FenixKernel

// TaskExecutor executes an ExecutionPackage inside the Kernel.
type TaskExecutor = internalKernel.TaskExecutor

// ProviderFactory is the public facade for creating AI providers.
type ProviderFactory = internalKernel.ProviderFactory

// NewKernel creates a new FenixKernel instance.
func NewKernel() *FenixKernel {
	return internalKernel.NewKernel()
}

// NewProviderFactory creates a new ProviderFactory instance.
func NewProviderFactory() *ProviderFactory {
	return internalKernel.NewProviderFactory()
}
