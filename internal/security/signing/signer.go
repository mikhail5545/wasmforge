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

package signing

import (
	"context"
	"crypto"
	"fmt"

	"github.com/golang-jwt/jwt/v5"
	"github.com/mikhail5545/wasmforge/internal/security/key"
)

type Key struct {
	KID       string
	Algorithm string
	Signer    Signer
}

type ResolveParams struct {
	KID            string
	ProviderKeyRef string // Cloud resource reference; independent of the JWT kid.
	Algorithm      string // JWT algorithm, for example RS256 or ES256.
}

type Signer interface {
	// Sign accepts unhashed JWT signing input and returns an unencoded JOSE signature.
	Sign(ctx context.Context, input []byte) ([]byte, error)
}

type SignerProvider interface {
	ResolveSigner(ctx context.Context, params ResolveParams) (Key, error)
}

type databaseSignerProvider struct {
	keys key.Manager
}

func NewDatabaseProvider(keys key.Manager) (SignerProvider, error) {
	if keys == nil {
		return nil, fmt.Errorf("key manager is required")
	}
	return &databaseSignerProvider{keys: keys}, nil
}

type databaseSigner struct {
	method     jwt.SigningMethod
	privateKey crypto.PrivateKey
}

func (s *databaseSigner) Sign(ctx context.Context, input []byte) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return s.method.Sign(string(input), s.privateKey)
}

func (p *databaseSignerProvider) ResolveSigner(ctx context.Context, params ResolveParams) (Key, error) {
	switch params.Algorithm {
	case "RS256", "RS384", "RS512",
		"PS256", "PS384", "PS512",
		"ES256", "ES384", "ES512",
		"EdDSA":
	default:
		return Key{}, fmt.Errorf("unsupported signing algorithm: %s", params.Algorithm)
	}

	method := jwt.GetSigningMethod(params.Algorithm)
	if method == nil {
		return Key{}, fmt.Errorf("signing method unavailable: %s", params.Algorithm)
	}

	pair, err := p.keys.Resolve(ctx, key.ResolveParams{
		KID:       params.KID,
		Algorithm: params.Algorithm,
	})
	if err != nil {
		return Key{}, err
	}
	if pair.PrivateKey == nil {
		return Key{}, key.NewPrivateKeyUnavailableError(params.KID)
	}

	return Key{
		KID:       pair.KID,
		Algorithm: params.Algorithm,
		Signer: &databaseSigner{
			method:     method,
			privateKey: pair.PrivateKey,
		},
	}, nil
}
