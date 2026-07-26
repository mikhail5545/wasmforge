package v1

import (
	"context"
	"testing"

	"github.com/mikhail5545/wasmforge/internal/runtime/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInvocationStateIsExplicitAndVersionOwned(t *testing.T) {
	state := &State{Context: core.Context{Request: &core.RequestContext{Path: "/v1"}}, Config: []byte(`{"enabled":true}`)}
	ctx := WithState(context.Background(), state)

	loaded, ok := FromContext(ctx)
	require.True(t, ok)
	assert.Same(t, state, loaded)
	assert.Equal(t, "/v1", loaded.Context.Request.Path)
}

func TestStableStatusCodesDoNotOverlap(t *testing.T) {
	assert.NotEqual(t, StatusNotFound, StatusInvalidMemory)
	assert.NotEqual(t, StatusInvalidMemory, StatusInvalidArgument)
}
