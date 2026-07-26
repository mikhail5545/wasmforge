package wasm

import (
	"testing"

	"github.com/mikhail5545/wasmforge/internal/runtime/core"
	"github.com/stretchr/testify/assert"
)

func TestEntrypointCandidatesPreserveV1Compatibility(t *testing.T) {
	assert.Equal(t, []string{"before_auth", "on_request"}, entrypointCandidates(core.ExecutionModePlugin, core.ExecutionPhaseBeforeAuth))
	assert.Equal(t, []string{"after_upstream", "on_response"}, entrypointCandidates(core.ExecutionModePlugin, core.ExecutionPhaseAfterUpstream))
	assert.Equal(t, []string{"handle_request", "on_request"}, entrypointCandidates(core.ExecutionModeApp, core.ExecutionPhaseTerminal))
}
