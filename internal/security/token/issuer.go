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
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	routemodel "github.com/mikhail5545/wasmforge/internal/models/route"
	"github.com/mikhail5545/wasmforge/internal/security/signing"
	"go.uber.org/zap"
)

//go:generate mockgen -destination=../../mocks/security/token/issuer.go -package=token . Issuer

type Issuer interface {
	IssueToken(ctx context.Context, claims map[string]any, config *routemodel.AuthIssuance) (string, error)
}
type issuer struct {
	providers map[routemodel.AuthIssuanceBackend]signing.SignerProvider
	logger    *zap.Logger
}

func NewIssuer(providers map[routemodel.AuthIssuanceBackend]signing.SignerProvider, logger *zap.Logger) (Issuer, error) {
	if len(providers) == 0 {
		return nil, fmt.Errorf("signer providers are not configured")
	}

	return &issuer{
		providers: providers,
		logger:    logger.Named("security-token-issuer"),
	}, nil
}

func (i *issuer) getSignerProvider(backend routemodel.AuthIssuanceBackend) (signing.SignerProvider, error) {
	if len(i.providers) == 0 {
		return nil, fmt.Errorf("signer providers are not configured")
	}
	provider, ok := i.providers[backend]
	if !ok {
		return nil, fmt.Errorf("signer provider for backend %q is not configured", backend)
	}
	return provider, nil
}

func (i *issuer) IssueToken(ctx context.Context, claims map[string]any, config *routemodel.AuthIssuance) (string, error) {
	if config == nil {
		return "", fmt.Errorf("auth config is required")
	}
	if config.KeyID == "" {
		return "", fmt.Errorf("key_id is required in auth config for token issuance")
	}
	if config.Backend != routemodel.AuthIssuanceBackendDatabase && config.ProviderKeyRef == nil {
		return "", fmt.Errorf("provider_key_ref is required in auth config for token issuance with backend %q", config.Backend)
	}

	if claims == nil {
		claims = make(map[string]any)
	}
	if err := validateClaims(claims); err != nil {
		return "", err
	}

	claims = applyCustomClaimsMapping(claims, config)

	now := time.Now()
	if _, ok := claims["exp"]; !ok {
		claims["exp"] = now.Add(time.Duration(config.TTL) * time.Second).Unix()
	}
	if _, ok := claims["iat"]; !ok {
		claims["iat"] = now.Unix()
	}
	if _, ok := claims["nbf"]; !ok {
		claims["nbf"] = now.Unix()
	}
	if config.Issuer != "" {
		if _, ok := claims["iss"]; !ok {
			claims["iss"] = config.Issuer
		}
	}
	if len(config.Audiences) > 0 {
		if _, ok := claims["aud"]; !ok {
			claims["aud"] = config.Audiences
		}
	}

	signerProvider, err := i.getSignerProvider(config.Backend)
	if err != nil {
		return "", fmt.Errorf("failed to get signer provider: %w", err)
	}

	method := jwt.GetSigningMethod(config.Algorithm)
	if method == nil {
		return "", fmt.Errorf("unsupported signing algorithm: %s", config.Algorithm)
	}
	params := signing.ResolveParams{
		KID:       config.KeyID,
		Algorithm: method.Alg(),
	}
	if config.Backend != routemodel.AuthIssuanceBackendDatabase && config.ProviderKeyRef != nil {
		params.ProviderKeyRef = *config.ProviderKeyRef
	}
	signingKey, err := signerProvider.ResolveSigner(ctx, params)
	if err != nil {
		return "", fmt.Errorf("failed to resolve signer: %w", err)
	}

	token := jwt.NewWithClaims(method, jwt.MapClaims(claims))

	token.Header["kid"] = config.KeyID

	signed, err := token.SignedString(signingKey.Signer)
	if err != nil {
		return "", fmt.Errorf("failed to sign token: %w", err)
	}
	return signed, nil
}

func validateClaims(claims map[string]any) error {
	for name, value := range claims {
		if _, err := json.Marshal(value); err != nil {
			return fmt.Errorf("claim %q is not JSON serializable: %w", name, err)
		}
	}
	return nil
}

func applyCustomClaimsMapping(claims map[string]any, config *routemodel.AuthIssuance) map[string]any {
	if len(config.ClaimsMapping) == 0 {
		return claims
	}

	for src, dest := range config.ClaimsMapping {
		if val, ok := claims[src]; ok {
			claims[dest] = val
		}
	}
	return claims
}
