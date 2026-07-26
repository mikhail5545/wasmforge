/*
 * Copyright (c) 2026. Mikhail Kulik.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package reqctx

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	configmodel "github.com/mikhail5545/wasmforge/internal/models/auth/config"
	"github.com/mikhail5545/wasmforge/internal/runtime/core"
	authsvc "github.com/mikhail5545/wasmforge/internal/services/auth"
)

// AuthContext holds authentication-related information for a request.
type AuthContext struct {
	IsAuthenticated bool
	ValidatedToken  *authsvc.ValidatedToken
	AuthConfig      *configmodel.AuthConfig
	Subject         string
	Error           error
}

// RequestState holds the state of a request as it is processed through the middleware chain.
type RequestState struct {
	Interrupted bool         // Did the plugin interrupt the request?
	StatusCode  int          // If interrupted, the status code to return
	Body        []byte       // If interrupted, the body to return
	RouteID     uuid.UUID    // ID of the matched route
	AuthContext *AuthContext // Authentication context for this request
}

type stateKey struct{}

// WithRequestState adds the RequestState to the reqctx.
func WithRequestState(ctx context.Context, state *RequestState) context.Context {
	return context.WithValue(ctx, stateKey{}, state)
}

// RequestStateFromContext retrieves the RequestState from the reqctx.
// It panics if the RequestState is not present, so it should only be called after ensuring it has been set.
func RequestStateFromContext(ctx context.Context) *RequestState {
	return ctx.Value(stateKey{}).(*RequestState)
}

// RequestStateFromContextSafe retrieves the RequestState from the reqctx, returning nil if not present.
func RequestStateFromContextSafe(ctx context.Context) *RequestState {
	if val := ctx.Value(stateKey{}); val != nil {
		return val.(*RequestState)
	}
	return nil
}

// RuntimeAuthContext returns a transport-neutral snapshot for a WASM invocation.
// It deliberately copies token claims and slices so runtime code cannot mutate
// authentication service state shared by the HTTP request.
func (s *RequestState) RuntimeAuthContext() *core.AuthContext {
	if s == nil || s.AuthContext == nil {
		return nil
	}
	auth := s.AuthContext
	out := &core.AuthContext{IsAuthenticated: auth.IsAuthenticated, Subject: auth.Subject}
	if auth.Error != nil {
		out.ErrorCode = "authentication_error"
	}
	if token := auth.ValidatedToken; token != nil {
		claims := make(map[string]any, len(token.Claims))
		for key, value := range token.Claims {
			claims[key] = value
		}
		out.Token = &core.TokenContext{
			KeyID: token.KeyID, Algorithm: token.Algorithm, Issuer: token.Issuer,
			Audience: append([]string(nil), token.Audience...), Claims: claims,
			ExpiresAt: token.ExpiresAt, IssuedAt: token.IssuedAt, NotBefore: token.NotBefore,
		}
	}
	if policy := auth.AuthConfig; policy != nil {
		out.Policy = &core.AuthPolicyContext{
			Enabled: policy.Enabled, ValidateTokens: policy.ValidateTokens, IssueTokens: policy.IssueTokens,
			TokenAudience: policy.TokenAudience, TokenIssuer: policy.TokenIssuer,
		}
	}
	return out
}

func RuntimeAuthContextFromRequest(r *http.Request) *core.AuthContext {
	if r == nil {
		return nil
	}
	return RequestStateFromContextSafe(r.Context()).RuntimeAuthContext()
}
