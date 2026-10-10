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
	"encoding/asn1"
	"fmt"
)

const (
	p256CurveByteLen = 32
	p384CurveByteLen = 48
	p521CurveByteLen = 66 // 521 bits rounded up to the nearest byte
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

// Signer is an interface for signing JWTs.
// New signer should be created for each signing operation, as the underlying signer
// depends on the provided algorithm and key identifier.
type Signer interface {
	// Sign accepts unhashed JWT signing input and returns an unencoded JOSE signature.
	Sign(ctx context.Context, input []byte) ([]byte, error)
}

// SignerProvider is an interface for resolving signers based on provided parameters.
type SignerProvider interface {
	// ResolveSigner resolves a signer based on the provided parameters.
	// New signer should be created for each call to this method - for each signing operation, as
	// the underlying signer depends on the provided algorithm and key identifier.
	ResolveSigner(ctx context.Context, params ResolveParams) (Key, error)
	Name() string
	// SupportedAlgorithms returns all signing algorithms, supported by the provider in JWT method alg() format.
	SupportedAlgorithms() []string
}

func convertEcdsa(signature []byte, byteLen int) ([]byte, error) {
	// | AlgorithmSpec | Curve      | R length | S length |
	// | ECDSA_SHA_256 | NIST P-256 | 32 bytes | 32 bytes |
	// | ECDSA_SHA_384 | NIST P-384 | 48 bytes | 48 bytes |
	// | ECDSA_SHA_512 | NIST P-521 | 66 bytes | 66 bytes |

	var sig ecdsaSignature
	rest, err := asn1.Unmarshal(signature, &sig)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal ECDSA signature: %w", err)
	}
	if !areValidEcdsaSignatureComponents(rest, sig) {
		return nil, fmt.Errorf("invalid ECDSA signature components")
	}

	rBytes := sig.R.Bytes()
	sBytes := sig.S.Bytes()

	out := make([]byte, 2*byteLen)

	if len(rBytes) > byteLen {
		return nil, fmt.Errorf("R component of ECDSA signature is too long")
	}
	copy(out[byteLen-len(rBytes):byteLen], rBytes)

	if len(sBytes) > byteLen {
		return nil, fmt.Errorf("S component of ECDSA signature is too long")
	}
	copy(out[2*byteLen-len(sBytes):], sBytes)

	return out, nil
}

func areValidEcdsaSignatureComponents(rest []byte, sig ecdsaSignature) bool {
	return len(rest) == 0 && sig.R != nil && sig.S != nil && sig.R.Sign() > 0 && sig.S.Sign() > 0
}
