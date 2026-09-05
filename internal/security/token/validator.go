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

package token

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/golang-jwt/jwt/v5"
	routemodel "github.com/mikhail5545/wasmforge/internal/models/route"
	"github.com/mikhail5545/wasmforge/internal/security/key"
	"go.uber.org/zap"
)

type validator struct {
	keys   key.Manager
	jwks   *key.JWKSCache
	logger *zap.Logger
}

func NewValidator(keys key.Manager, jwks *key.JWKSCache, logger *zap.Logger) (Validator, error) {
	if keys == nil {
		return nil, fmt.Errorf("key manager is required")
	}
	return &validator{
		keys:   keys,
		jwks:   jwks,
		logger: logger.Named("security-token-validator"),
	}, nil
}

func (v *validator) ValidateToken(ctx context.Context, tokenString string, config *routemodel.AuthConfig) (*ValidatedToken, error) {
	if config == nil {
		return nil, fmt.Errorf("auth config is required")
	}
	if tokenString == "" {
		return nil, ErrTokenMalformed
	}
	allowed, err := allowedAlgorithms(config)
	if err != nil {
		return nil, err
	}

	var token *jwt.Token
	switch config.KeyBackendType {
	case routemodel.KeyBackendTypeJWKS:
		token, err = v.fromJWKS(tokenString, config)
	case routemodel.KeyBackendTypeDatabase:
		token, err = v.fromDatabase(ctx, tokenString, allowed)
	default:
		return nil, fmt.Errorf("%w: unsupported key backend type: %s", ErrKeyResolution, config.KeyBackendType)
	}
	if err != nil {
		switch {
		case errors.Is(err, jwt.ErrTokenMalformed):
			return nil, fmt.Errorf("%w: %v", ErrTokenMalformed, err)
		case errors.Is(err, jwt.ErrTokenExpired):
			return nil, fmt.Errorf("%w: %v", ErrTokenExpired, err)
		case errors.Is(err, jwt.ErrTokenNotValidYet):
			return nil, fmt.Errorf("%w: %v", ErrTokenNotValidYet, err)
		case errors.Is(err, jwt.ErrTokenSignatureInvalid):
			return nil, fmt.Errorf("%w: %v", ErrInvalidSignature, err)
		default:
			return nil, fmt.Errorf("%w: %v", ErrTokenInvalid, err)
		}
	}

	if !token.Valid {
		return nil, ErrTokenInvalid
	}

	alg := token.Method.Alg()
	if !slices.Contains(allowed, alg) {
		return nil, fmt.Errorf("%w: %s", ErrAlgorithmNotAllowed, alg)
	}

	claims, ok := token.Claims.(*jwt.MapClaims)
	if !ok {
		return nil, fmt.Errorf("%w: invalid claims type", ErrTokenInvalid)
	}
	if err := validateConfiguredClaims(*claims, config); err != nil {
		return nil, err
	}

	expiresAt, _ := (*claims).GetExpirationTime()
	issuedAt, _ := (*claims).GetIssuedAt()
	notBefore, _ := (*claims).GetNotBefore()
	validated := &ValidatedToken{
		Claims:    map[string]any(*claims),
		KeyID:     headerString(token, "kid"),
		Algorithm: token.Method.Alg(),
	}
	validated.Subject, _ = (*claims).GetSubject()
	validated.Issuer, _ = (*claims).GetIssuer()
	validated.Audience, _ = (*claims).GetAudience()
	if expiresAt != nil {
		validated.ExpiresAt = expiresAt.Time
	}
	if issuedAt != nil {
		validated.IssuedAt = issuedAt.Time
	}
	if notBefore != nil {
		validated.NotBefore = notBefore.Time
	}
	return validated, nil
}

func (v *validator) fromDatabase(ctx context.Context, tokenString string, allowedAlgorithms []string) (*jwt.Token, error) {
	token, err := jwt.ParseWithClaims(tokenString, &jwt.MapClaims{}, func(parsed *jwt.Token) (any, error) {
		algorithm := parsed.Method.Alg()
		if !slices.Contains(allowedAlgorithms, algorithm) {
			return nil, fmt.Errorf("%w: %s", ErrAlgorithmNotAllowed, algorithm)
		}
		kid, _ := parsed.Header["kid"].(string)
		if kid == "" {
			return nil, fmt.Errorf("%w: token kid is missing", ErrKeyResolution)
		}
		pair, resolveErr := v.keys.Resolve(ctx, key.ResolveParams{KID: kid, Algorithm: algorithm})
		if resolveErr != nil {
			return nil, fmt.Errorf("%w: %v", ErrKeyResolution, resolveErr)
		}
		return pair.PublicKey, nil
	})
	if err != nil {
		return nil, err
	}
	return token, nil
}

func (v *validator) fromJWKS(tokenString string, config *routemodel.AuthConfig) (*jwt.Token, error) {
	keyFunc, err := v.jwks.GetOrCreate(config.JWKSUrl)
	if err != nil {
		return nil, fmt.Errorf("%w: failed to get JWKS keyfunc: %v", ErrKeyResolution, err)
	}

	token, err := jwt.ParseWithClaims(tokenString, &jwt.MapClaims{}, keyFunc.Keyfunc)
	if err != nil {
		return nil, err
	}
	return token, nil
}

func allowedAlgorithms(config *routemodel.AuthConfig) ([]string, error) {
	if len(config.AllowedAlgorithms) == 0 || string(config.AllowedAlgorithms) == "null" {
		return []string{"RS256"}, nil
	}
	var algorithms routemodel.AllowedAlgorithms
	if err := json.Unmarshal(config.AllowedAlgorithms, &algorithms); err != nil || len(algorithms.Algorithms) == 0 {
		return nil, fmt.Errorf("%w: invalid allowed algorithms", ErrAlgorithmNotAllowed)
	}
	return algorithms.Algorithms, nil
}

func headerString(token *jwt.Token, name string) string {
	value, _ := token.Header[name].(string)
	return value
}

func validateConfiguredClaims(claims jwt.MapClaims, config *routemodel.AuthConfig) error {
	issuer, _ := claims.GetIssuer()
	if config.TokenIssuer != "" && issuer != config.TokenIssuer {
		return fmt.Errorf("%w: expected %s, got %s", ErrInvalidIssuer, config.TokenIssuer, issuer)
	}

	audience, _ := claims.GetAudience()
	if config.TokenAudience != "" && !slices.Contains(audience, config.TokenAudience) {
		return fmt.Errorf("%w: expected %s", ErrInvalidAudience, config.TokenAudience)
	}

	if config.KeyBackendType == routemodel.KeyBackendTypeJWKS {
		tid, ok := claims["tid"].(string)
		if !ok || tid != config.TenantID {
			return fmt.Errorf("%w: expected %s, got %s", ErrInvalidTenantID, config.TenantID, tid)
		}
	}

	if len(config.RequiredClaims) > 0 {
		var required routemodel.RequiredClaims
		if err := json.Unmarshal(config.RequiredClaims, &required); err != nil {
			return fmt.Errorf("%w: invalid required claims configuration", ErrTokenInvalid)
		}
		if len(required.Claims) == 0 {
			return nil
		}

		for _, name := range required.Claims {
			if _, ok := claims[name]; !ok {
				return fmt.Errorf("%w: %s", ErrMissingClaim, name)
			}
		}
	}
	return nil
}
