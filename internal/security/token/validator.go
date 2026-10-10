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
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/golang-jwt/jwt/v5"
	routemodel "github.com/mikhail5545/wasmforge/internal/models/route"
	"github.com/mikhail5545/wasmforge/internal/security/key"
	"go.uber.org/zap"
)

//go:generate mockgen -destination=../../mocks/security/token/validator.go -package=token . Validator

type ValidatedToken struct {
	Subject   string         `json:"subject"`
	KeyID     string         `json:"keyId,omitempty"`
	Algorithm string         `json:"algorithm,omitempty"`
	Issuer    string         `json:"issuer"`
	Audience  []string       `json:"audience"`
	Claims    map[string]any `json:"claims"`
	ExpiresAt time.Time      `json:"expiresAt"`
	IssuedAt  time.Time      `json:"issuedAt"`
	NotBefore time.Time      `json:"notBefore"`
}

type Validator interface {
	ValidateToken(ctx context.Context, tokenString string, config *routemodel.AuthValidation) (*ValidatedToken, error)
}

type validator struct {
	keys   key.Manager
	jwks   *key.JWKSCache
	logger *zap.Logger
}

func NewValidator(keys key.Manager, jwks *key.JWKSCache, logger *zap.Logger) (Validator, error) {
	if keys == nil {
		return nil, fmt.Errorf("key manager is required")
	}
	if jwks == nil {
		return nil, fmt.Errorf("JWKS cache is required")
	}
	return &validator{
		keys:   keys,
		jwks:   jwks,
		logger: logger.Named("security-token-validator"),
	}, nil
}

func (v *validator) ValidateToken(ctx context.Context, tokenString string, config *routemodel.AuthValidation) (*ValidatedToken, error) {
	if config == nil {
		return nil, fmt.Errorf("auth config is required")
	}
	if tokenString == "" {
		return nil, ErrTokenMalformed
	}

	var token *jwt.Token
	var err error
	switch config.Backend {
	case routemodel.AuthValidationBackendJWKS:
		token, err = v.fromJWKS(tokenString, config)
	case routemodel.AuthValidationBackendDatabase:
		token, err = v.fromDatabase(ctx, tokenString, config.AllowedAlgorithms)
	default:
		return nil, fmt.Errorf("%w: unsupported key backend type: %s", ErrKeyResolution, config.Backend)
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
	if !slices.Contains(config.AllowedAlgorithms, alg) {
		return nil, fmt.Errorf("%w: %s", ErrAlgorithmNotAllowed, alg)
	}

	claims, ok := token.Claims.(*jwt.MapClaims)
	if !ok {
		return nil, fmt.Errorf("%w: invalid claims type", ErrTokenInvalid)
	}
	if err := validateConfiguredClaims(*claims, config); err != nil {
		return nil, err
	}

	expiresAt, err := (*claims).GetExpirationTime()
	if err != nil {
		return nil, fmt.Errorf("%w: failed to get expiration time: %v", ErrTokenInvalid, err)
	}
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

func (v *validator) fromJWKS(tokenString string, config *routemodel.AuthValidation) (*jwt.Token, error) {
	if config.JWKSUrl == nil {
		return nil, fmt.Errorf("%w: JWKS URL is required for JWKS backend", ErrKeyResolution)
	}
	keyFunc, err := v.jwks.GetOrCreate(*config.JWKSUrl)
	if err != nil {
		return nil, fmt.Errorf("%w: failed to get JWKS keyfunc: %v", ErrKeyResolution, err)
	}

	token, err := jwt.ParseWithClaims(tokenString, &jwt.MapClaims{}, keyFunc.Keyfunc)
	if err != nil {
		return nil, err
	}
	return token, nil
}

func headerString(token *jwt.Token, name string) string {
	value, _ := token.Header[name].(string)
	return value
}

func validateConfiguredClaims(claims jwt.MapClaims, config *routemodel.AuthValidation) error {
	iss, _ := claims.GetIssuer()
	if iss != config.ExpectedIssuer {
		return fmt.Errorf("%w: expected %s, got %s", ErrInvalidIssuer, config.ExpectedIssuer, iss)
	}

	if err := validateAudience(claims, config); err != nil {
		return err
	}

	if len(config.RequiredClaims) > 0 {
		for _, name := range config.RequiredClaims {
			if _, ok := claims[name]; !ok {
				return fmt.Errorf("%w: %s", ErrMissingClaim, name)
			}
		}
	}
	return nil
}

func validateAudience(claims jwt.MapClaims, config *routemodel.AuthValidation) error {
	if len(config.ExpectedAudiences) == 0 || config.ExpectedAudienceMatchingStrategy == "" {
		return fmt.Errorf("%w: expected audiences and matching strategy are required", ErrInvalidAudience)
	}

	audience, _ := claims.GetAudience()
	if len(audience) == 0 {
		return fmt.Errorf("%w: token has no audience claim", ErrInvalidAudience)
	}
	switch config.ExpectedAudienceMatchingStrategy {
	case routemodel.AudienceMatchingStrategyAny:
		return validateAnyAudience(audience, config.ExpectedAudiences)
	case routemodel.AudienceMatchingStrategyExact:
		return validateExactAudience(audience, config.ExpectedAudiences)
	case routemodel.AudienceMatchingStrategySubset:
		return validateSubsetAudience(audience, config.ExpectedAudiences)
	case routemodel.AudienceMatchingStrategySuperset:
		return validateSupersetAudience(audience, config.ExpectedAudiences)
	}
	return fmt.Errorf("%w: unknown audience matching strategy", ErrInvalidAudience)
}

// validateAnyAudience checks if any of the expected audiences are present in the parsed audiences.
func validateAnyAudience(parsed []string, expected []string) error {
	for _, exp := range expected {
		if slices.Contains(parsed, exp) {
			return nil
		}
	}
	return fmt.Errorf("%w: expected any of %v, got %v", ErrInvalidAudience, expected, parsed)
}

// validateExactAudience checks if the parsed audiences exactly match the expected audiences (order does not matter).
func validateExactAudience(parsed []string, expected []string) error {
	if len(parsed) != len(expected) {
		return fmt.Errorf("%w: expected %v, got %v", ErrInvalidAudience, expected, parsed)
	}
	have := make(map[string]struct{}, len(parsed))
	for _, aud := range parsed {
		have[aud] = struct{}{}
	}
	for _, exp := range expected {
		if _, ok := have[exp]; !ok {
			return fmt.Errorf("%w: expected %v, got %v", ErrInvalidAudience, expected, parsed)
		}
	}
	return nil
}

// validateSubsetAudience checks if the parsed audiences are a subset of the expected audiences.
func validateSubsetAudience(parsed []string, expected []string) error {
	expect := make(map[string]struct{}, len(expected))
	for _, aud := range expected {
		expect[aud] = struct{}{}
	}
	for _, aud := range parsed {
		if _, ok := expect[aud]; !ok {
			return fmt.Errorf("%w: expected subset of %v, got %v", ErrInvalidAudience, expected, parsed)
		}
	}
	return nil
}

// validateSupersetAudience checks if the parsed audiences are a superset of the expected audiences.
func validateSupersetAudience(parsed []string, expected []string) error {
	expect := make(map[string]struct{}, len(expected))
	for _, aud := range expected {
		expect[aud] = struct{}{}
	}
	matched := 0
	for _, aud := range parsed {
		if _, ok := expect[aud]; ok {
			matched++
		}
	}
	if matched != len(expected) {
		return fmt.Errorf("%w: expected superset of %v, got %v", ErrInvalidAudience, expected, parsed)
	}
	return nil
}
