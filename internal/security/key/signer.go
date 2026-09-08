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

package key

import (
	"context"
	"crypto"
	"fmt"

	gkms "cloud.google.com/go/kms/apiv1"
	"github.com/aws/aws-sdk-go-v2/service/kms"
	"github.com/golang-jwt/jwt/v5"
)

type SigningKey struct {
	KID       string
	Algorithm string
	Signer    Signer
}

type Signer interface {
	Sign(ctx context.Context, input []byte) ([]byte, error)
}

type SignerProvider interface {
	ResolveSigner(ctx context.Context, params ResolveParams) (SigningKey, error)
}

type databaseSignerProvider struct {
	keys Manager
}

type awsKMSSignerProvider struct {
	client kms.Client
}

type gcpKMSProvider struct {
	client gkms.KeyManagementClient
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

func (p *databaseSignerProvider) ResolveSigner(ctx context.Context, params ResolveParams) (SigningKey, error) {
	switch params.Algorithm {
	case "RS256", "RS384", "RS512",
		"PS256", "PS384", "PS512",
		"ES256", "ES384", "ES512",
		"EdDSA":
	default:
		return SigningKey{}, fmt.Errorf("unsupported signing algorithm: %s", params.Algorithm)
	}

	method := jwt.GetSigningMethod(params.Algorithm)
	if method == nil {
		return SigningKey{}, fmt.Errorf("signing method unavailable: %s", params.Algorithm)
	}

	pair, err := p.keys.Resolve(ctx, params)
	if err != nil {
		return SigningKey{}, err
	}
	if pair.PrivateKey == nil {
		return SigningKey{}, NewPrivateKeyUnavailableError(params.KID)
	}

	return SigningKey{
		KID:       pair.KID,
		Algorithm: params.Algorithm,
		Signer: &databaseSigner{
			method:     method,
			privateKey: pair.PrivateKey,
		},
	}, nil
}
