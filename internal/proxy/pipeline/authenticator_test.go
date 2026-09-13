/*
 * Copyright (c) 2026. Mikhail Kulik.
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

package pipeline

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/mocks/database/auth/audit"
	"github.com/mikhail5545/wasmforge/internal/mocks/database/route"
	"github.com/mikhail5545/wasmforge/internal/mocks/security/token"
	routemodel "github.com/mikhail5545/wasmforge/internal/models/route"
	"github.com/mikhail5545/wasmforge/internal/runtime/core"
	token2 "github.com/mikhail5545/wasmforge/internal/security/token"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

func authContextForRequest(r *http.Request) *core.AuthContext {
	return &core.AuthContext{IsAuthenticated: true, Subject: r.Header.Get("X-Subject")}
}

func setup(t *testing.T) (*RouteAuthenticator, *route.MockRepository, *audit.MockRepository, *token.MockIssuer, *token.MockValidator, func()) {
	ctrl := gomock.NewController(t)
	routeRepo := route.NewMockRepository(ctrl)
	auditRepo := audit.NewMockRepository(ctrl)
	tokenIssuer := token.NewMockIssuer(ctrl)
	tokenValidator := token.NewMockValidator(ctrl)

	logger := zap.NewNop()

	authenticator := NewAuthenticator(AuthenticatorParams{
		ConfigRepo: routeRepo,
		AuditRepo:  auditRepo,
		Issuer:     tokenIssuer,
		Validator:  tokenValidator,
	}, logger)

	return authenticator, routeRepo, auditRepo, tokenIssuer, tokenValidator, func() {
		ctrl.Finish()
		_ = logger.Sync()
	}
}

func TestRouteAuthenticator_Authenticate(t *testing.T) {
	authenticator, mockRouteRepo, mockAuditRepo, mockTokenIssuer, mockTokenValidator, teardown := setup(t)
	defer teardown()

	routeID, _ := uuid.NewV7()

	for _, tt := range []struct {
		name             string
		setupMocks       func()
		exchange         *Exchange
		expectedOutcome  core.Outcome
		expectedExchange *Exchange
		expectedError    error
	}{
		{
			name: "successful authentication",
			setupMocks: func() {
				mockRouteRepo.EXPECT().GetAuthConfig(gomock.Any(), gomock.Any()).Return(&routemodel.AuthConfig{
					IssueTokens:    true,
					ValidateTokens: true,
					Enabled:        true,
					Issuance:       &routemodel.AuthIssuance{},
					Validation: &routemodel.AuthValidation{
						ExpectedAudiences:                []string{"test-audience"},
						ExpectedAudienceMatchingStrategy: routemodel.AudienceMatchingStrategyExact,
						ExpectedIssuer:                   "test-issuer",
					},
				}, nil)
				mockTokenValidator.EXPECT().ValidateToken(gomock.Any(), gomock.Any(), gomock.Any()).Return(&token2.ValidatedToken{
					Subject:   "alice",
					KeyID:     "key123",
					Algorithm: "HS256",
					Issuer:    "test-issuer",
					Audience:  []string{"test-audience"},
					Claims:    map[string]interface{}{"role": "admin"},
					ExpiresAt: time.Now().Add(1 * time.Hour),
					IssuedAt:  time.Now(),
				}, nil)
				mockAuditRepo.EXPECT().Create(gomock.Any(), gomock.Any()).Return(nil)

				mockTokenIssuer.EXPECT().IssueToken(gomock.Any(), gomock.Any(), gomock.Any()).Return("new-token", nil)
				mockAuditRepo.EXPECT().Create(gomock.Any(), gomock.Any()).Return(nil)
			},
			exchange: &Exchange{
				Request: core.RequestContext{
					Path:   "/",
					Header: http.Header{"Authorization": []string{"Bearer valid-token"}, "X-Subject": []string{"alice"}},
				},
				RouteID: routeID,
			},
			expectedOutcome: core.OutcomeContinue,
			expectedExchange: &Exchange{
				Request: core.RequestContext{
					Path:   "/",
					Header: http.Header{"Authorization": []string{"Bearer new-token"}, "X-Subject": []string{"alice"}},
				},
				RouteID:  routeID,
				Response: nil,
				Auth: &core.AuthContext{
					IsAuthenticated: true,
					Subject:         "alice",
					Token: &core.TokenContext{
						KeyID:     "key123",
						Algorithm: "HS256",
						Issuer:    "test-issuer",
						Audience:  []string{"test-audience"},
						Claims:    map[string]interface{}{"role": "admin"},
						ExpiresAt: time.Now().Add(1 * time.Hour),
						IssuedAt:  time.Now(),
					},
					Policy: &core.AuthPolicyContext{
						ExpectedIssuer:           "test-issuer",
						ExpectedAudiences:        []string{"test-audience"},
						AudienceMatchingStrategy: routemodel.AudienceMatchingStrategyExact.String(),
						Enabled:                  true,
						ValidateTokens:           true,
						IssueTokens:              true,
					},
				},
			},
			expectedError: nil,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.setupMocks()
			outcome, err := authenticator.Authenticate(context.Background(), tt.exchange)
			assert.Equal(t, tt.expectedOutcome, outcome)
			assert.Equal(t, tt.expectedExchange.Request, tt.exchange.Request)
			assert.Equal(t, tt.expectedExchange.RouteID, tt.exchange.RouteID)
			assert.Equal(t, tt.expectedExchange.Auth.IsAuthenticated, tt.exchange.Auth.IsAuthenticated)
			assert.Equal(t, tt.expectedExchange.Auth.Subject, tt.exchange.Auth.Subject)
			assert.Equal(t, tt.expectedExchange.Auth.Policy, tt.exchange.Auth.Policy)
			assert.Equal(t, tt.expectedExchange.Auth.Token.KeyID, tt.exchange.Auth.Token.KeyID)
			assert.Equal(t, tt.expectedExchange.Auth.Token.Claims, tt.exchange.Auth.Token.Claims)
			assert.False(t, tt.exchange.Auth.Token.ExpiresAt.IsZero())
			assert.False(t, tt.exchange.Auth.Token.IssuedAt.IsZero())
			assert.Equal(t, tt.expectedError, err)
		})
	}
}

/*
func TestMiddlewareAuthenticatorCapturesSuccessfulRequestMutation(t *testing.T) {
//	authenticator, mockRouteRepo, mockAuditRepo, mockTokenIssuer, mockTokenValidator, teardown := setup(t)
//	defer teardown()
//
//
//
//	request := httptest.NewRequest(http.MethodGet, "/", nil)
//	exchange := &Exchange{Request: core.RequestContext{Path: "/", Method: http.MethodGet, Header: make(http.Header)}}
//	ctx := context.WithValue(context.Background(), requestKey{}, request)
//
//	outcome, err := auth.Authenticate(ctx, exchange)
//	require.NoError(t, err)
//	assert.Equal(t, core.OutcomeContinue, outcome)
//	assert.Equal(t, http.MethodPut, exchange.Request.Method)
//	assert.Equal(t, []string{"alice"}, exchange.Request.Header["X-Subject"])
//	require.NotNil(t, exchange.Auth)
//	assert.Equal(t, "alice", exchange.Auth.Subject)
}
//
func TestMiddlewareAuthenticatorCapturesRejection(t *testing.T) {
//	auth := MiddlewareAuthenticator{Middleware: func(http.Handler) http.Handler {
//		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
//			w.Header().Set("Content-Type", "application/json")
//			w.WriteHeader(http.StatusUnauthorized)
//			_, _ = w.Write([]byte(`{"error":"missing_token"}`))
//		})
//	}}
//	request := httptest.NewRequest(http.MethodGet, "/", nil)
//	exchange := &Exchange{Request: core.RequestContext{Path: "/", Method: http.MethodGet, Header: make(http.Header)}}
//	ctx := context.WithValue(context.Background(), requestKey{}, request)
//
//	outcome, err := auth.Authenticate(ctx, exchange)
//	require.NoError(t, err)
//	assert.Equal(t, core.OutcomeRespond, outcome)
//	require.NotNil(t, exchange.Response)
//	assert.Equal(t, http.StatusUnauthorized, exchange.Response.StatusCode)
//	assert.JSONEq(t, `{"error":"missing_token"}`, string(exchange.Response.Body))
}
//
func TestPipelineStopsAfterAuthenticationResponse(t *testing.T) {
//	terminalCalled := false
//	p := Pipeline{
//		Runtime: runtimeStub{invoke: func(core.InvocationRequest) (core.InvocationResult, error) {
//			return core.InvocationResult{Outcome: core.OutcomeContinue}, nil
//		}},
//		Authenticator: AuthenticatorFunc(func(_ context.Context, exchange *Exchange) (core.Outcome, error) {
//			exchange.Response = &Response{StatusCode: http.StatusForbidden, Header: make(http.Header)}
//			return core.OutcomeRespond, nil
//		}),
//		Terminal: terminalFunc(func(context.Context, *Exchange) error { terminalCalled = true; return nil }),
//	}
//
//	exchange := &Exchange{}
//	require.NoError(t, p.Execute(context.Background(), exchange))
//	assert.False(t, terminalCalled)
//	assert.Equal(t, http.StatusForbidden, exchange.Response.StatusCode)
}
*/
