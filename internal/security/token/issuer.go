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
	"github.com/mikhail5545/wasmforge/internal/security/key"
	"go.uber.org/zap"
)

type Issuer interface {
	IssueToken(ctx context.Context, claims map[string]any, config *routemodel.AuthConfig) (string, error)
}
type issuer struct {
	keys   key.Manager
	logger *zap.Logger
}

func NewIssuer(keys key.Manager, logger *zap.Logger) (Issuer, error) {
	if keys == nil {
		return nil, fmt.Errorf("key manager is required")
	}
	if logger == nil {
		logger = zap.NewNop()
	}
	return &issuer{keys: keys, logger: logger.Named("security-token-issuer")}, nil
}

func (i *issuer) IssueToken(ctx context.Context, claims map[string]any, config *routemodel.AuthConfig) (string, error) {
	if config == nil {
		return "", fmt.Errorf("auth config is required")
	}
	if claims == nil {
		claims = make(map[string]any)
	}
	if err := validateClaims(claims); err != nil {
		return "", err
	}
	algorithm := signingAlgorithm(config.Metadata)
	// The storage record contains the key family; asking the key manager to
	// resolve the concrete JWT algorithm keeps issuance and validation aligned.
	keyID := ""
	var privateKey any
	// A database-backed issuer needs an application-level active-key selector.
	// The KID is intentionally required in metadata rather than guessed from
	// arbitrary rows, which makes rotation deterministic.
	var metadata struct {
		KeyID string `json:"key_id"`
	}
	if len(config.Metadata) > 0 {
		_ = json.Unmarshal(config.Metadata, &metadata)
	}
	keyID = metadata.KeyID
	if keyID == "" {
		return "", fmt.Errorf("key_id is required in auth metadata for token issuance")
	}
	pair, err := i.keys.Resolve(ctx, key.ResolveParams{KID: keyID, Algorithm: algorithm})
	if err != nil {
		return "", fmt.Errorf("resolve signing key: %w", err)
	}
	privateKey = pair.PrivateKey

	now := time.Now()
	if _, ok := claims["exp"]; !ok {
		claims["exp"] = now.Add(time.Duration(config.TokenTTLSeconds) * time.Second).Unix()
	}
	if _, ok := claims["iat"]; !ok {
		claims["iat"] = now.Unix()
	}
	if _, ok := claims["nbf"]; !ok {
		claims["nbf"] = now.Unix()
	}
	if config.TokenIssuer != "" {
		if _, ok := claims["iss"]; !ok {
			claims["iss"] = config.TokenIssuer
		}
	}
	if config.TokenAudience != "" {
		if _, ok := claims["aud"]; !ok {
			claims["aud"] = config.TokenAudience
		}
	}

	method := jwt.GetSigningMethod(algorithm)
	if method == nil {
		return "", fmt.Errorf("unsupported signing algorithm %q", algorithm)
	}
	token := jwt.NewWithClaims(method, jwt.MapClaims(claims))
	token.Header["kid"] = keyID
	return token.SignedString(privateKey)
}

func signingAlgorithm(raw []byte) string {
	var metadata struct {
		SigningAlgorithm string `json:"signing_algorithm"`
	}
	if len(raw) > 0 && json.Unmarshal(raw, &metadata) == nil && metadata.SigningAlgorithm != "" {
		return metadata.SigningAlgorithm
	}
	return "RS256"
}

func validateClaims(claims map[string]any) error {
	for name, value := range claims {
		if _, err := json.Marshal(value); err != nil {
			return fmt.Errorf("claim %q is not JSON serializable: %w", name, err)
		}
	}
	return nil
}
