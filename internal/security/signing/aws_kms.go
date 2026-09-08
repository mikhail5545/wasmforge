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
	"crypto/sha256"
	"crypto/sha512"
	"encoding/asn1"
	"fmt"
	"math/big"
	"slices"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/kms"
	"github.com/aws/aws-sdk-go-v2/service/kms/types"
)

const (
	p256CurveByteLen = 32
	p384CurveByteLen = 48
	p521CurveByteLen = 66 // 521 bits rounded up to the nearest byte
)

type AWSClient interface {
	Sign(context.Context, *kms.SignInput, ...func(*kms.Options)) (*kms.SignOutput, error)
	GetPublicKey(ctx context.Context, params *kms.GetPublicKeyInput, optFns ...func(*kms.Options)) (*kms.GetPublicKeyOutput, error)
}

type AwsAlgorithmSpec struct {
	Name            string
	KmsSpec         types.SigningAlgorithmSpec
	MessageType     types.MessageType
	CoordinateSize  int
	HashFunc        func([]byte) []byte
	DecodeSignature func([]byte) ([]byte, error)
}

var SupportedAwsAlgorithms = map[string]AwsAlgorithmSpec{
	"RS256": {
		Name:        "RS256",
		KmsSpec:     types.SigningAlgorithmSpecRsassaPkcs1V15Sha256,
		MessageType: types.MessageTypeDigest,
		HashFunc: func(data []byte) []byte {
			hash := sha256.Sum256(data)
			return hash[:]
		},
		DecodeSignature: func(signature []byte) ([]byte, error) {
			return signature, nil
		},
	},
	"RS384": {
		Name:        "RS384",
		KmsSpec:     types.SigningAlgorithmSpecRsassaPkcs1V15Sha384,
		MessageType: types.MessageTypeDigest,
		HashFunc: func(data []byte) []byte {
			hash := sha512.Sum384(data)
			return hash[:]
		},
		DecodeSignature: func(signature []byte) ([]byte, error) {
			return signature, nil
		},
	},
	"RS512": {
		Name:        "RS512",
		KmsSpec:     types.SigningAlgorithmSpecRsassaPkcs1V15Sha512,
		MessageType: types.MessageTypeDigest,
		HashFunc: func(data []byte) []byte {
			hash := sha512.Sum512(data)
			return hash[:]
		},
		DecodeSignature: func(signature []byte) ([]byte, error) {
			return signature, nil
		},
	},
	"PS256": {
		Name:        "PS256",
		KmsSpec:     types.SigningAlgorithmSpecRsassaPssSha256,
		MessageType: types.MessageTypeDigest,
		HashFunc: func(data []byte) []byte {
			hash := sha256.Sum256(data)
			return hash[:]
		},
		DecodeSignature: func(signature []byte) ([]byte, error) {
			return signature, nil
		},
	},
	"PS384": {
		Name:        "PS384",
		KmsSpec:     types.SigningAlgorithmSpecRsassaPssSha384,
		MessageType: types.MessageTypeDigest,
		HashFunc: func(data []byte) []byte {
			hash := sha512.Sum384(data)
			return hash[:]
		},
		DecodeSignature: func(signature []byte) ([]byte, error) {
			return signature, nil
		},
	},
	"PS512": {
		Name:        "PS512",
		KmsSpec:     types.SigningAlgorithmSpecRsassaPssSha512,
		MessageType: types.MessageTypeDigest,
		HashFunc: func(data []byte) []byte {
			hash := sha512.Sum512(data)
			return hash[:]
		},
		DecodeSignature: func(signature []byte) ([]byte, error) {
			return signature, nil
		},
	},
	"ES256": {
		Name:        "ES256",
		KmsSpec:     types.SigningAlgorithmSpecEcdsaSha256,
		MessageType: types.MessageTypeDigest,
		HashFunc: func(data []byte) []byte {
			hash := sha256.Sum256(data)
			return hash[:]
		},
		CoordinateSize: p256CurveByteLen,
		DecodeSignature: func(signature []byte) ([]byte, error) {
			return convertEcdsa(signature, p256CurveByteLen)
		},
	},
	"ES384": {
		Name:        "ES384",
		KmsSpec:     types.SigningAlgorithmSpecEcdsaSha384,
		MessageType: types.MessageTypeDigest,
		HashFunc: func(data []byte) []byte {
			hash := sha512.Sum384(data)
			return hash[:]
		},
		CoordinateSize: p384CurveByteLen,
		DecodeSignature: func(signature []byte) ([]byte, error) {
			return convertEcdsa(signature, p384CurveByteLen)
		},
	},
	"ES512": {
		Name:        "ES512",
		KmsSpec:     types.SigningAlgorithmSpecEcdsaSha512,
		MessageType: types.MessageTypeDigest,
		HashFunc: func(data []byte) []byte {
			hash := sha512.Sum512(data)
			return hash[:]
		},
		CoordinateSize: p521CurveByteLen,
		DecodeSignature: func(signature []byte) ([]byte, error) {
			return convertEcdsa(signature, p521CurveByteLen)
		},
	},
	"Ed25519": {
		Name:        "Ed25519",
		KmsSpec:     types.SigningAlgorithmSpecEd25519Sha512,
		MessageType: types.MessageTypeRaw,
		HashFunc: func(data []byte) []byte {
			return data
		},
		DecodeSignature: func(signature []byte) ([]byte, error) {
			return signature, nil
		},
	},
	"EdDSA": {
		Name:        "EdDSA",
		KmsSpec:     types.SigningAlgorithmSpecEd25519Sha512,
		MessageType: types.MessageTypeRaw,
		HashFunc: func(data []byte) []byte {
			return data
		},
		DecodeSignature: func(signature []byte) ([]byte, error) {
			return signature, nil
		},
	},
}

type ecdsaSignature struct {
	R *big.Int
	S *big.Int
}

type awsSigner struct {
	client AWSClient
	keyARN string
	algo   AwsAlgorithmSpec
}

type AwsProvider struct {
	client AWSClient
}

func NewAWSProvider(client AWSClient) (*AwsProvider, error) {
	if client == nil {
		return nil, fmt.Errorf("AWS KMS client is required")
	}
	return &AwsProvider{client: client}, nil
}

func (s *awsSigner) Sign(ctx context.Context, input []byte) ([]byte, error) {
	result, err := s.client.Sign(ctx, &kms.SignInput{
		KeyId:            aws.String(s.keyARN),
		Message:          s.algo.HashFunc(input),
		MessageType:      s.algo.MessageType,
		SigningAlgorithm: s.algo.KmsSpec,
	})
	if err != nil {
		return nil, fmt.Errorf("AWS KMS signing: %w", err)
	}
	if result == nil || len(result.Signature) == 0 {
		return nil, fmt.Errorf("AWS KMS returned an empty signature")
	}

	return s.algo.DecodeSignature(result.Signature)
}

func (p *AwsProvider) ResolveSigner(ctx context.Context, params ResolveParams) (Key, error) {
	if params.KID == "" || params.ProviderKeyRef == "" {
		return Key{}, fmt.Errorf("kid and provider key reference are required")
	}
	result, err := p.client.GetPublicKey(ctx, &kms.GetPublicKeyInput{
		KeyId: aws.String(params.ProviderKeyRef),
	})
	if err != nil {
		return Key{}, fmt.Errorf("AWS KMS get public key: %w", err)
	}
	if result == nil || len(result.PublicKey) == 0 {
		return Key{}, fmt.Errorf("AWS KMS returned an empty public key")
	}
	if result.KeyUsage != types.KeyUsageTypeSignVerify {
		return Key{}, fmt.Errorf("AWS KMS key usage is not SIGN_VERIFY: %s", result.KeyUsage)
	}

	spec, ok := SupportedAwsAlgorithms[params.Algorithm]
	if !ok {
		return Key{}, fmt.Errorf("unsupported signing algorithm for AWS KMS: %s", params.Algorithm)
	}
	if aws.ToString(result.KeyId) == "" {
		return Key{}, fmt.Errorf("AWS KMS returned an empty key ARN")
	}
	if !slices.Contains(result.SigningAlgorithms, spec.KmsSpec) ||
		!compatibleAWSKey(params.Algorithm, result.KeySpec) {
		return Key{}, fmt.Errorf("AWS KMS key is incompatible with %s", params.Algorithm)
	}

	signer := &awsSigner{
		client: p.client,
		keyARN: aws.ToString(result.KeyId),
		algo:   spec,
	}
	return Key{
		KID:       params.KID,
		Algorithm: params.Algorithm,
		Signer:    signer,
	}, nil
}

func compatibleAWSKey(algorithm string, spec types.KeySpec) bool {
	switch algorithm {
	case "RS256", "RS384", "RS512", "PS256", "PS384", "PS512":
		return spec == types.KeySpecRsa2048 || spec == types.KeySpecRsa3072 || spec == types.KeySpecRsa4096
	case "ES256":
		return spec == types.KeySpecEccNistP256
	case "ES384":
		return spec == types.KeySpecEccNistP384
	case "ES512":
		return spec == types.KeySpecEccNistP521
	case "EdDSA", "Ed25519":
		return spec == types.KeySpecEccNistEdwards25519
	}
	return false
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
	if len(rest) != 0 || sig.R == nil || sig.S == nil || sig.R.Sign() <= 0 || sig.S.Sign() <= 0 {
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
