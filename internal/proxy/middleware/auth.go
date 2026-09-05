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

package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	auditrepo "github.com/mikhail5545/wasmforge/internal/database/auth/audit"
	routerepo "github.com/mikhail5545/wasmforge/internal/database/route"
	auditmodel "github.com/mikhail5545/wasmforge/internal/models/auth/audit"
	"github.com/mikhail5545/wasmforge/internal/proxy/reqctx"
	"github.com/mikhail5545/wasmforge/internal/security/token"
	"github.com/mikhail5545/wasmforge/internal/services/auth/metadata"
	"go.uber.org/zap"
)

type authMiddleware struct {
	routeRepo routerepo.Repository
	validator token.Validator
	issuer    token.Issuer
	auditRepo auditrepo.Repository
	logger    *zap.Logger
}

type NewAuthMiddlewareParams struct {
	RouteRepo routerepo.Repository
	Validator token.Validator
	Issuer    token.Issuer
	AuditRepo auditrepo.Repository
}

// NewAuthMiddleware creates a new authentication middleware that validates and manages JWTs.
func NewAuthMiddleware(params NewAuthMiddlewareParams, logger *zap.Logger) func(http.Handler) http.Handler {
	am := &authMiddleware{
		routeRepo: params.RouteRepo,
		validator: params.Validator,
		issuer:    params.Issuer,
		auditRepo: params.AuditRepo,
		logger:    logger.With(zap.String("component", "auth-middleware")),
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			am.ServeHTTP(w, r, next)
		})
	}
}

func (m *authMiddleware) ServeHTTP(w http.ResponseWriter, r *http.Request, next http.Handler) {
	ctx := r.Context()
	state := reqctx.RequestStateFromContext(ctx)
	logger := reqctx.LoggerFromContext(ctx)

	// Initialize auth context
	state.AuthContext = &reqctx.AuthContext{
		IsAuthenticated: false,
	}

	// Get RouteID from context
	routeID, ok := reqctx.RouteIDFromContext(ctx)
	if !ok || routeID == uuid.Nil {
		logger.Warn("RouteID not found in context, skipping auth middleware")
		next.ServeHTTP(w, r)
		return
	}

	authConfig, err := m.routeRepo.GetAuthConfig(ctx, routeID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			logger.Error("auth config not found for route", zap.String("route_id", routeID.String()))
			m.respondError(w, http.StatusNotFound, "auth_config_not_found", "Auth config not found for route")
			return
		}
		logger.Error("failed to get auth config for route", zap.String("route_id", routeID.String()), zap.Error(err))
		m.respondError(w, http.StatusInternalServerError, "internal_error", "Internal server error")
		return
	}

	// If auth config doesn't exist or is disabled, continue to next handler
	if authConfig == nil || !authConfig.Enabled {
		logger.Debug("auth config not found or disabled for route", zap.String("route_id", routeID.String()))
		next.ServeHTTP(w, r)
		return
	}

	state.AuthContext.AuthConfig = authConfig

	// If token validation is enabled, validate the bearer token
	if authConfig.ValidateTokens {
		t := m.extractBearerToken(r)
		if t == "" {
			logger.Warn("missing bearer token for protected route", zap.String("route_id", routeID.String()))
			m.respondError(w, http.StatusUnauthorized, "missing_token", "Missing or invalid authorization header")
			return
		}

		validatedToken, err := m.validator.ValidateToken(ctx, t, authConfig)
		if err != nil {
			m.handleValidationError(ctx, w, logger, routeID, err)
			return
		}

		state.AuthContext.ValidatedToken = validatedToken
		state.AuthContext.Subject = validatedToken.Subject
		state.AuthContext.IsAuthenticated = true

		logger.Debug("token validated successfully",
			zap.String("route_id", routeID.String()),
			zap.String("subject", validatedToken.Subject))

		// Log successful validation to audit
		m.logAudit(ctx, logAuditParams{
			RouteID: routeID,
			Action:  auditmodel.ActionValidate,
			Result:  auditmodel.ResultSuccess,
			Subject: validatedToken.Subject,
		}, logger)
	}

	// If token issuance is enabled, optionally issue a token for upstream
	if authConfig.IssueTokens {
		claims := make(map[string]interface{})
		if state.AuthContext.Subject != "" {
			claims["sub"] = state.AuthContext.Subject
		}

		issuedToken, err := m.issuer.IssueToken(ctx, claims, authConfig)
		if err != nil {
			logger.Warn("failed to issue token",
				zap.String("route_id", routeID.String()),
				zap.Error(err))
			m.logAudit(ctx, logAuditParams{
				RouteID:  routeID,
				Action:   auditmodel.ActionIssue,
				Result:   auditmodel.ResultFailure,
				Subject:  state.AuthContext.Subject,
				ErrorMsg: err.Error(),
			}, logger)
			// Don't fail the request if token issuance fails, just log it
		} else {
			headerName := metadata.UpstreamAuthHeader(authConfig)
			headerValue := issuedToken
			if strings.EqualFold(headerName, "Authorization") {
				headerValue = fmt.Sprintf("Bearer %s", issuedToken)
			}
			r.Header.Set(headerName, headerValue)
			logger.Debug("token issued successfully", zap.String("route_id", routeID.String()), zap.String("upstream_header", headerName))
			m.logAudit(ctx, logAuditParams{
				RouteID:  routeID,
				Action:   auditmodel.ActionIssue,
				Result:   auditmodel.ResultSuccess,
				Subject:  state.AuthContext.Subject,
				ErrorMsg: "",
			}, logger)
		}
	}

	next.ServeHTTP(w, r)
}

func (m *authMiddleware) extractBearerToken(r *http.Request) string {
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		return ""
	}

	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
		return ""
	}

	return strings.TrimSpace(parts[1])
}

func (m *authMiddleware) handleValidationError(
	ctx context.Context,
	w http.ResponseWriter,
	logger *zap.Logger,
	routeID uuid.UUID,
	err error,
) {
	logger.Warn("token validation failed",
		zap.String("route_id", routeID.String()),
		zap.Error(err))

	// Log failed validation to audit
	m.logAudit(ctx, logAuditParams{
		RouteID:  routeID,
		Action:   auditmodel.ActionValidate,
		Result:   auditmodel.ResultFailure,
		Subject:  "",
		ErrorMsg: err.Error(),
	}, logger)

	switch {
	case errors.Is(err, token.ErrTokenMalformed):
		m.respondError(w, http.StatusUnauthorized, "malformed_token", "Token is malformed")
	case errors.Is(err, token.ErrTokenExpired):
		m.respondError(w, http.StatusUnauthorized, "token_expired", "Token has expired")
	case errors.Is(err, token.ErrTokenNotValidYet):
		m.respondError(w, http.StatusUnauthorized, "token_not_valid_yet", "Token is not valid yet")
	case errors.Is(err, token.ErrTokenInvalid):
		m.respondError(w, http.StatusUnauthorized, "invalid_token", "Invalid token")
	case errors.Is(err, token.ErrInvalidSignature):
		m.respondError(w, http.StatusUnauthorized, "invalid_signature", "Invalid token signature")
	case errors.Is(err, token.ErrAlgorithmNotAllowed):
		m.respondError(w, http.StatusUnauthorized, "algorithm_not_allowed", "Token algorithm is not allowed")
	case errors.Is(err, token.ErrKeyResolution):
		m.respondError(w, http.StatusUnauthorized, "key_resolution_failed", "Failed to resolve signing key")
	case errors.Is(err, token.ErrInvalidIssuer):
		m.respondError(w, http.StatusForbidden, "invalid_issuer", "Token issuer is not trusted")
	case errors.Is(err, token.ErrInvalidAudience):
		m.respondError(w, http.StatusForbidden, "invalid_audience", "Token audience is not valid for this service")
	case errors.Is(err, token.ErrMissingClaim):
		m.respondError(w, http.StatusForbidden, "missing_claim", "Token is missing required claims")
	default:
		m.respondError(w, http.StatusUnauthorized, "authentication_failed", "Authentication failed")
	}
}

func (m *authMiddleware) respondError(w http.ResponseWriter, statusCode int, code string, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)

	response := map[string]any{
		"error": message,
		"code":  code,
	}

	if err := json.NewEncoder(w).Encode(response); err != nil {
		m.logger.Error("failed to encode error response", zap.Error(err))
	}
}

type logAuditParams struct {
	RouteID  uuid.UUID
	Action   auditmodel.Action
	Result   auditmodel.Result
	Subject  string
	ErrorMsg string
}

func (m *authMiddleware) logAudit(ctx context.Context, params logAuditParams, logger *zap.Logger) {
	audit := &auditmodel.AuthAudit{
		RouteID:      params.RouteID,
		Action:       params.Action,
		Result:       params.Result,
		Subject:      params.Subject,
		ErrorMessage: params.ErrorMsg,
	}

	if err := m.auditRepo.Create(ctx, audit); err != nil {
		logger.Warn("failed to create audit log", zap.Error(err))
	}
}
