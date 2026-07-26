package pipeline

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mikhail5545/wasmforge/internal/runtime/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAtomicHTTPHandlerSwapsCompletePlan(t *testing.T) {
	runtime := runtimeStub{invoke: func(core.InvocationRequest) (core.InvocationResult, error) {
		return core.InvocationResult{Outcome: core.OutcomeContinue}, nil
	}}
	plan := func(body string) *Pipeline {
		return &Pipeline{Runtime: runtime, Terminal: terminalFunc(func(_ context.Context, exchange *Exchange) error {
			exchange.Response = &Response{StatusCode: http.StatusOK, Headers: make(http.Header), Body: []byte(body)}
			return nil
		})}
	}

	handler, err := NewAtomicHTTPHandler(plan("old"), 1024)
	require.NoError(t, err)
	first := httptest.NewRecorder()
	handler.ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/", nil))
	assert.Equal(t, "old", first.Body.String())

	require.NoError(t, handler.Swap(plan("new"), 1024))
	second := httptest.NewRecorder()
	handler.ServeHTTP(second, httptest.NewRequest(http.MethodGet, "/", nil))
	assert.Equal(t, "new", second.Body.String())
}

func TestAtomicHTTPHandlerRejectsIncompletePlan(t *testing.T) {
	_, err := NewAtomicHTTPHandler(&Pipeline{}, 0)
	require.ErrorContains(t, err, "runtime")
}
