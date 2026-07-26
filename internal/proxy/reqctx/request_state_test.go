package reqctx

import (
	"errors"
	"testing"

	configmodel "github.com/mikhail5545/wasmforge/internal/models/auth/config"
	authsvc "github.com/mikhail5545/wasmforge/internal/services/auth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRuntimeAuthContextCreatesIndependentSnapshot(t *testing.T) {
	state := &RequestState{AuthContext: &AuthContext{
		IsAuthenticated: true,
		Subject:         "subject-1",
		Error:           errors.New("private validator detail"),
		ValidatedToken: &authsvc.ValidatedToken{
			KeyID: "key-1", Claims: map[string]any{"role": "admin"}, Audience: []string{"api"},
		},
		AuthConfig: &configmodel.AuthConfig{Enabled: true, ValidateTokens: true, TokenIssuer: "issuer"},
	}}

	snapshot := state.RuntimeAuthContext()
	require.NotNil(t, snapshot)
	assert.True(t, snapshot.IsAuthenticated)
	assert.Equal(t, "subject-1", snapshot.Subject)
	assert.Equal(t, "authentication_error", snapshot.ErrorCode)
	require.NotNil(t, snapshot.Token)
	assert.Equal(t, "admin", snapshot.Token.Claims["role"])
	require.NotNil(t, snapshot.Policy)
	assert.Equal(t, "issuer", snapshot.Policy.TokenIssuer)

	state.AuthContext.ValidatedToken.Claims["role"] = "viewer"
	state.AuthContext.ValidatedToken.Audience[0] = "changed"
	assert.Equal(t, "admin", snapshot.Token.Claims["role"])
	assert.Equal(t, []string{"api"}, snapshot.Token.Audience)
}

func TestRuntimeAuthContextHandlesMissingState(t *testing.T) {
	var state *RequestState
	assert.Nil(t, state.RuntimeAuthContext())
	assert.Nil(t, (&RequestState{}).RuntimeAuthContext())
}
