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
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	auditrepo "github.com/mikhail5545/wasmforge/internal/database/auth/audit"
	auditmodel "github.com/mikhail5545/wasmforge/internal/models/auth/audit"
	routemodel "github.com/mikhail5545/wasmforge/internal/models/route"
	"github.com/mikhail5545/wasmforge/internal/runtime/core"
	"github.com/mikhail5545/wasmforge/internal/security/token"
	"go.uber.org/zap"
)

// RouteAuthenticator implements authentication logic for
// token validation and issuance according to the route AuthConfig.
type RouteAuthenticator struct {
	configRepo AuthConfigRepository
	validator  token.Validator
	issuer     token.Issuer
	auditRepo  auditrepo.Repository
	logger     *zap.Logger
}

// AuthConfigRepository is the narrow read dependency required by request
// authentication. Keeping this interface here prevents the pipeline from
// depending on the route write repository or any legacy middleware package.
type AuthConfigRepository interface {
	GetAuthConfig(context.Context, uuid.UUID) (*routemodel.AuthConfig, error)
}

type AuthenticatorParams struct {
	ConfigRepo AuthConfigRepository
	Validator  token.Validator
	Issuer     token.Issuer
	AuditRepo  auditrepo.Repository
}

func NewAuthenticator(params AuthenticatorParams, logger *zap.Logger) *RouteAuthenticator {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &RouteAuthenticator{
		configRepo: params.ConfigRepo,
		validator:  params.Validator,
		issuer:     params.Issuer,
		auditRepo:  params.AuditRepo,
		logger:     logger.Named("route-authenticator"),
	}
}

func (a RouteAuthenticator) Authenticate(ctx context.Context, exchange *Exchange) (core.Outcome, error) {
	if exchange == nil {
		return "", errors.New("authentication exchange is required")
	}
	exchange.Auth = &core.AuthContext{IsAuthenticated: false}
	if a.configRepo == nil {
		return "", errors.New("authentication config repository is required")
	}
	authConfig, err := a.configRepo.GetAuthConfig(ctx, exchange.RouteID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			// Auth configuration is optional. A route without a row is an
			// explicitly unauthenticated route, not a request failure.
			return core.OutcomeContinue, nil
		}
		a.logger.Error("failed to get auth config for route", zap.String("route_id", exchange.RouteID.String()), zap.Error(err))
		return "", fmt.Errorf("failed to get auth config for route: %w", err)
	}

	// Continue if auth config is disabled or nil
	if authConfig == nil || !authConfig.Enabled {
		return core.OutcomeContinue, nil
	}

	exchange.Auth.Policy = &core.AuthPolicyContext{
		Enabled:        true,
		ValidateTokens: authConfig.ValidateTokens,
		IssueTokens:    authConfig.IssueTokens,
	}
	if authConfig.Validation != nil {
		exchange.Auth.Policy.ExpectedAudiences = authConfig.Validation.ExpectedAudiences
		exchange.Auth.Policy.AudienceMatchingStrategy = authConfig.Validation.ExpectedAudienceMatchingStrategy.String()
		exchange.Auth.Policy.ExpectedIssuer = authConfig.Validation.ExpectedIssuer
	}

	if authConfig.ValidateTokens {
		if a.validator == nil {
			return "", errors.New("token validator is required")
		}
		if authConfig.Validation == nil {
			a.logger.Error("token validation is enabled but validation config is missing", zap.String("route_id", exchange.RouteID.String()))
			return "", fmt.Errorf("token validation is enabled but validation config is missing for route %s", exchange.RouteID.String())
		}

		bearer := extractBearerToken(exchange.Request)
		if bearer == "" {
			a.logger.Warn("missing bearer token for protected route", zap.String("route_id", exchange.RouteID.String()))
			exchange.Response = a.errorResponse(http.StatusUnauthorized, "missing_token", "Missing or invalid authentication header.")
			return core.OutcomeRespond, nil
		}

		validatedToken, err := a.validator.ValidateToken(ctx, bearer, authConfig.Validation)
		if err != nil {
			exchange.Response = a.handleValidationError(ctx, exchange.RouteID, err)
			return core.OutcomeRespond, nil
		}

		exchange.Auth.Token = &core.TokenContext{
			KeyID:     validatedToken.KeyID,
			Algorithm: validatedToken.Algorithm,
			Issuer:    validatedToken.Issuer,
			Audience:  copyAudience(validatedToken.Audience),
			Claims:    copyClaims(validatedToken.Claims),
			ExpiresAt: validatedToken.ExpiresAt,
			IssuedAt:  validatedToken.IssuedAt,
			NotBefore: validatedToken.NotBefore,
		}
		exchange.Auth.IsAuthenticated = true
		exchange.Auth.Subject = validatedToken.Subject

		a.logAudit(ctx, &auditmodel.AuthAudit{
			RouteID: exchange.RouteID,
			Action:  auditmodel.ActionValidate,
			Result:  auditmodel.ResultSuccess,
			Subject: validatedToken.Subject,
		})
	}

	if authConfig.IssueTokens {
		if a.issuer == nil {
			return "", errors.New("token issuer is required")
		}
		if authConfig.Issuance == nil {
			a.logger.Error("token issuance is enabled but issuance config is missing", zap.String("route_id", exchange.RouteID.String()))
			return "", fmt.Errorf("token issuance is enabled but issuance config is missing for route %s", exchange.RouteID.String())
		}

		claims := make(map[string]any)
		if exchange.Auth.Subject != "" {
			claims["sub"] = exchange.Auth.Subject
		}

		issuedToken, err := a.issuer.IssueToken(ctx, claims, authConfig.Issuance)
		if err != nil {
			a.logger.Error("failed to issue token", zap.String("route_id", exchange.RouteID.String()), zap.Error(err))
			a.logAudit(ctx, &auditmodel.AuthAudit{
				RouteID:      exchange.RouteID,
				Action:       auditmodel.ActionIssue,
				Result:       auditmodel.ResultFailure,
				Subject:      exchange.Auth.Subject,
				ErrorMessage: err.Error(),
			})
			return "", fmt.Errorf("failed to issue token for route: %w", err)
		}

		headerName := resolveAuthHeaderOverride(authConfig.Issuance)
		headerValue := issuedToken
		if strings.EqualFold(headerName, "Authorization") {
			headerValue = fmt.Sprintf("Bearer %s", issuedToken)
		}

		// Write the issued token to the request header for upstream services
		exchange.Request.Header.Set(headerName, headerValue)
		a.logAudit(ctx, &auditmodel.AuthAudit{
			RouteID: exchange.RouteID,
			Action:  auditmodel.ActionIssue,
			Result:  auditmodel.ResultSuccess,
			Subject: exchange.Auth.Subject,
		})
	}

	return core.OutcomeContinue, nil
}

func (a RouteAuthenticator) errorResponse(statusCode int, code, message string) *Response {
	body, err := json.Marshal(map[string]any{
		"error": message,
		"code":  code,
	})
	if err != nil {
		a.logger.Error("failed to marshal error response body", zap.Error(err))
	}

	return &Response{
		Header:     map[string][]string{"Content-Type": {"application/json"}},
		StatusCode: statusCode,
		Body:       body,
	}
}

func (a RouteAuthenticator) handleValidationError(ctx context.Context, routeID uuid.UUID, err error) *Response {
	a.logger.Warn("authentication failed", zap.String("route_id", routeID.String()), zap.Error(err))

	a.logAudit(ctx, &auditmodel.AuthAudit{
		RouteID:      routeID,
		Action:       auditmodel.ActionValidate,
		Result:       auditmodel.ResultFailure,
		Subject:      "",
		ErrorMessage: err.Error(),
	})

	switch {
	case errors.Is(err, token.ErrTokenMalformed):
		return a.errorResponse(http.StatusUnauthorized, "malformed_token", "Token is malformed.")
	case errors.Is(err, token.ErrTokenExpired):
		return a.errorResponse(http.StatusUnauthorized, "token_expired", "Token has expired.")
	case errors.Is(err, token.ErrTokenNotValidYet):
		return a.errorResponse(http.StatusUnauthorized, "token_not_valid_yet", "Token is not valid yet.")
	case errors.Is(err, token.ErrTokenInvalid):
		return a.errorResponse(http.StatusUnauthorized, "invalid_token", "Invalid token.")
	case errors.Is(err, token.ErrInvalidSignature):
		return a.errorResponse(http.StatusUnauthorized, "invalid_signature", "Invalid token signature.")
	case errors.Is(err, token.ErrAlgorithmNotAllowed):
		return a.errorResponse(http.StatusUnauthorized, "algorithm_not_allowed", "Token algorithm is not allowed.")
	case errors.Is(err, token.ErrKeyResolution):
		return a.errorResponse(http.StatusUnauthorized, "key_resolution_failed", "Failed to resolve signing key.")
	case errors.Is(err, token.ErrInvalidIssuer):
		return a.errorResponse(http.StatusForbidden, "invalid_issuer", "Token issuer is not trusted.")
	case errors.Is(err, token.ErrInvalidAudience):
		return a.errorResponse(http.StatusForbidden, "invalid_audience", "Token audience is not valid.")
	case errors.Is(err, token.ErrMissingClaim):
		return a.errorResponse(http.StatusForbidden, "missing_claim", "Token is missing required claim.")
	default:
		return a.errorResponse(http.StatusUnauthorized, "authentication_failed", "Authentication failed.")
	}
}

func (a RouteAuthenticator) logAudit(ctx context.Context, audit *auditmodel.AuthAudit) {
	if a.auditRepo == nil {
		return
	}
	if err := a.auditRepo.Create(ctx, audit); err != nil {
		a.logger.Error("failed to create audit log entry", zap.Error(err))
	}
}

func extractBearerToken(request core.RequestContext) string {
	authHeader := request.Header.Get("Authorization")
	if authHeader == "" {
		return ""
	}

	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
		return ""
	}

	return strings.TrimSpace(parts[1])
}

func resolveAuthHeaderOverride(config *routemodel.AuthIssuance) string {
	if config.UpstreamAuthHeaderOverride == nil || *config.UpstreamAuthHeaderOverride == "" {
		return "Authorization"
	}
	return *config.UpstreamAuthHeaderOverride
}

func copyAudience(src []string) []string {
	dest := make([]string, len(src))
	copy(dest, src)
	return dest
}

func copyClaims(src map[string]any) map[string]any {
	dest := make(map[string]any)
	maps.Copy(dest, src)
	return dest
}
