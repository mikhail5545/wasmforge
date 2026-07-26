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

func authContextForRequest(r *http.Request) *core.AuthContext {
	return &core.AuthContext{IsAuthenticated: true, Subject: r.Header.Get("X-Subject")}
}

func TestMiddlewareAuthenticatorCapturesSuccessfulRequestMutation(t *testing.T) {
	auth := MiddlewareAuthenticator{
		Middleware: func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				r.Header.Set("X-Subject", "alice")
				r.Method = http.MethodPut
				next.ServeHTTP(w, r)
			})
		},
		Snapshot: authContextForRequest,
	}
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	exchange := &Exchange{Request: core.RequestContext{Path: "/", Method: http.MethodGet, Headers: make(http.Header)}}
	ctx := context.WithValue(context.Background(), requestKey{}, request)

	outcome, err := auth.Authenticate(ctx, exchange)
	require.NoError(t, err)
	assert.Equal(t, core.OutcomeContinue, outcome)
	assert.Equal(t, http.MethodPut, exchange.Request.Method)
	assert.Equal(t, []string{"alice"}, exchange.Request.Headers["X-Subject"])
	require.NotNil(t, exchange.Auth)
	assert.Equal(t, "alice", exchange.Auth.Subject)
}

func TestMiddlewareAuthenticatorCapturesRejection(t *testing.T) {
	auth := MiddlewareAuthenticator{Middleware: func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"missing_token"}`))
		})
	}}
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	exchange := &Exchange{Request: core.RequestContext{Path: "/", Method: http.MethodGet, Headers: make(http.Header)}}
	ctx := context.WithValue(context.Background(), requestKey{}, request)

	outcome, err := auth.Authenticate(ctx, exchange)
	require.NoError(t, err)
	assert.Equal(t, core.OutcomeRespond, outcome)
	require.NotNil(t, exchange.Response)
	assert.Equal(t, http.StatusUnauthorized, exchange.Response.StatusCode)
	assert.JSONEq(t, `{"error":"missing_token"}`, string(exchange.Response.Body))
}

func TestPipelineStopsAfterAuthenticationResponse(t *testing.T) {
	terminalCalled := false
	p := Pipeline{
		Runtime: runtimeStub{invoke: func(core.InvocationRequest) (core.InvocationResult, error) {
			return core.InvocationResult{Outcome: core.OutcomeContinue}, nil
		}},
		Authenticator: AuthenticatorFunc(func(_ context.Context, exchange *Exchange) (core.Outcome, error) {
			exchange.Response = &Response{StatusCode: http.StatusForbidden, Headers: make(http.Header)}
			return core.OutcomeRespond, nil
		}),
		Terminal: terminalFunc(func(context.Context, *Exchange) error { terminalCalled = true; return nil }),
	}

	exchange := &Exchange{}
	require.NoError(t, p.Execute(context.Background(), exchange))
	assert.False(t, terminalCalled)
	assert.Equal(t, http.StatusForbidden, exchange.Response.StatusCode)
}
