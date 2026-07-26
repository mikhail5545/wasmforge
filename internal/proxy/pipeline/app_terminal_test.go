package pipeline

import (
	"context"
	"testing"

	"github.com/mikhail5545/wasmforge/internal/runtime/core"
	"github.com/stretchr/testify/require"
)

func TestAppTerminalRejectsContinueOutcome(t *testing.T) {
	runtime := runtimeStub{invoke: func(req core.InvocationRequest) (core.InvocationResult, error) {
		require.Equal(t, core.ExecutionModeApp, req.ExecutionMode)
		return core.InvocationResult{Outcome: core.OutcomeContinue}, nil
	}}
	err := (AppTerminal{Runtime: runtime}).Execute(context.Background(), &Exchange{})
	require.ErrorContains(t, err, "non-terminal outcome")
}
