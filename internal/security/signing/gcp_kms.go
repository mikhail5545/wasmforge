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
	"fmt"
	"hash/crc32"

	"cloud.google.com/go/kms/apiv1/kmspb"
	"github.com/googleapis/gax-go/v2"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

type GCPClient interface {
	AsymmetricSign(context.Context, *kmspb.AsymmetricSignRequest, ...gax.CallOption) (*kmspb.AsymmetricSignResponse, error)
	GetPublicKey(context.Context, *kmspb.GetPublicKeyRequest, ...gax.CallOption) (*kmspb.PublicKey, error)
	Close() error
}

// GcpAlgorithmSpec defines the specification for a supported GCP KMS signing algorithm.
type GcpAlgorithmSpec struct {
	Name            string
	Spec            kmspb.CryptoKeyVersion_CryptoKeyVersionAlgorithm
	CoordinateSize  int
	Digest          func([]byte) (*kmspb.Digest, *wrapperspb.Int64Value)
	DecodeSignature func([]byte) ([]byte, error)
}

var SupportedGcpAlgorithms = map[string]GcpAlgorithmSpec{
	"RS256": {
		Name: "RS256",
		Spec: kmspb.CryptoKeyVersion_RSA_SIGN_PKCS1_2048_SHA256,
		Digest: func(data []byte) (*kmspb.Digest, *wrapperspb.Int64Value) {
			digest := sha256.Sum256(data)

			return &kmspb.Digest{
				Digest: &kmspb.Digest_Sha256{
					Sha256: digest[:],
				},
			}, wrapperspb.Int64(int64(crc32.Checksum(digest[:], crc32cTable)))
		},
		DecodeSignature: func(signature []byte) ([]byte, error) {
			return signature, nil
		},
		CoordinateSize: 0, // Not applicable for RSA
	},
	"RS512": {
		Name: "RS512",
		Spec: kmspb.CryptoKeyVersion_RSA_SIGN_PKCS1_4096_SHA512,
		Digest: func(data []byte) (*kmspb.Digest, *wrapperspb.Int64Value) {
			digest := sha512.Sum512(data)

			return &kmspb.Digest{
				Digest: &kmspb.Digest_Sha512{
					Sha512: digest[:],
				},
			}, wrapperspb.Int64(int64(crc32.Checksum(digest[:], crc32cTable)))
		},
		DecodeSignature: func(signature []byte) ([]byte, error) {
			return signature, nil
		},
		CoordinateSize: 0, // Not applicable for RSA
	},
	"PS256": {
		Name: "PS256",
		Spec: kmspb.CryptoKeyVersion_RSA_SIGN_PSS_2048_SHA256,
		Digest: func(data []byte) (*kmspb.Digest, *wrapperspb.Int64Value) {
			digest := sha256.Sum256(data)

			return &kmspb.Digest{
				Digest: &kmspb.Digest_Sha256{
					Sha256: digest[:],
				},
			}, wrapperspb.Int64(int64(crc32.Checksum(digest[:], crc32cTable)))
		},
		DecodeSignature: func(signature []byte) ([]byte, error) {
			return signature, nil
		},
		CoordinateSize: 0, // Not applicable for RSA
	},
	"PS512": {
		Name: "PS512",
		Spec: kmspb.CryptoKeyVersion_RSA_SIGN_PSS_4096_SHA512,
		Digest: func(data []byte) (*kmspb.Digest, *wrapperspb.Int64Value) {
			digest := sha512.Sum512(data)

			return &kmspb.Digest{
				Digest: &kmspb.Digest_Sha512{
					Sha512: digest[:],
				},
			}, wrapperspb.Int64(int64(crc32.Checksum(digest[:], crc32cTable)))
		},
		DecodeSignature: func(signature []byte) ([]byte, error) {
			return signature, nil
		},
		CoordinateSize: 0, // Not applicable for RSA
	},
	"ES256": {
		Name: "ES256",
		Spec: kmspb.CryptoKeyVersion_EC_SIGN_P256_SHA256,
		Digest: func(data []byte) (*kmspb.Digest, *wrapperspb.Int64Value) {
			digest := sha256.Sum256(data)

			return &kmspb.Digest{
				Digest: &kmspb.Digest_Sha256{
					Sha256: digest[:],
				},
			}, wrapperspb.Int64(int64(crc32.Checksum(digest[:], crc32cTable)))
		},
		DecodeSignature: func(signature []byte) ([]byte, error) {
			return convertEcdsa(signature, p256CurveByteLen)
		},
		CoordinateSize: p256CurveByteLen,
	},
	"ES384": {
		Name: "ES384",
		Spec: kmspb.CryptoKeyVersion_EC_SIGN_P384_SHA384,
		Digest: func(data []byte) (*kmspb.Digest, *wrapperspb.Int64Value) {
			digest := sha512.Sum384(data)

			return &kmspb.Digest{
				Digest: &kmspb.Digest_Sha384{
					Sha384: digest[:],
				},
			}, wrapperspb.Int64(int64(crc32.Checksum(digest[:], crc32cTable)))
		},
		DecodeSignature: func(signature []byte) ([]byte, error) {
			return convertEcdsa(signature, p384CurveByteLen)
		},
		CoordinateSize: p384CurveByteLen,
	},
	"Ed25519": {
		Name:   "Ed25519",
		Spec:   kmspb.CryptoKeyVersion_EC_SIGN_ED25519,
		Digest: nil, // Ed25519 does not hash the input
		DecodeSignature: func(signature []byte) ([]byte, error) {
			return signature, nil
		},
		CoordinateSize: p256CurveByteLen,
	},
}

type gcpSigner struct {
	client     GCPClient
	keyVersion string
	algorithm  GcpAlgorithmSpec
}

type GcpProvider struct {
	client GCPClient
}

func NewGCPProvider(client GCPClient) (*GcpProvider, error) {
	if client == nil {
		return nil, fmt.Errorf("gcp client is required")
	}
	return &GcpProvider{client: client}, nil
}

func (s *gcpSigner) Sign(ctx context.Context, input []byte) ([]byte, error) {
	req := &kmspb.AsymmetricSignRequest{
		Name: s.keyVersion,
	}
	if s.algorithm.Digest != nil {
		req.Digest, req.DigestCrc32C = s.algorithm.Digest(input)
	} else {
		req.Data = input
		req.DataCrc32C = wrapperspb.Int64(int64(crc32.Checksum(input, crc32cTable)))
	}

	result, err := s.client.AsymmetricSign(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("google cloud KMS signing: %w", err)
	}
	if result == nil || len(result.Signature) == 0 {
		return nil, fmt.Errorf("google cloud KMS returned an empty signature")
	}
	if result.Name != s.keyVersion {
		return nil, fmt.Errorf("google cloud KMS returned an unexpected key version")
	}
	if req.Digest != nil && !result.VerifiedDigestCrc32C ||
		req.Digest == nil && !result.VerifiedDataCrc32C {
		return nil, fmt.Errorf("google cloud KMS did not verify input checksum")
	}
	if result.SignatureCrc32C == nil || result.SignatureCrc32C.Value != int64(crc32.Checksum(result.Signature, crc32cTable)) {
		return nil, fmt.Errorf("google cloud KMS signature checksum mismatch")
	}

	return s.algorithm.DecodeSignature(result.Signature)
}

func (p *GcpProvider) ResolveSigner(ctx context.Context, params ResolveParams) (Key, error) {
	if params.KID == "" || params.ProviderKeyRef == "" {
		return Key{}, fmt.Errorf("kid and provider key reference are required")
	}
	result, err := p.client.GetPublicKey(ctx, &kmspb.GetPublicKeyRequest{
		Name: params.ProviderKeyRef,
	})
	if err != nil {
		return Key{}, fmt.Errorf("google cloud KMS get public key: %w", err)
	}
	if result == nil || len(result.Pem) == 0 {
		return Key{}, fmt.Errorf("google cloud KMS returned an empty public key")
	}

	if result.Name != params.ProviderKeyRef {
		return Key{}, fmt.Errorf("google cloud KMS returned a different key version: expected %s, got %s", params.ProviderKeyRef, result.Name)
	}

	algorithm := params.Algorithm
	if algorithm == "EdDSA" {
		algorithm = "Ed25519"
	}
	spec, ok := SupportedGcpAlgorithms[algorithm]
	if !ok {
		return Key{}, fmt.Errorf("unsupported signing algorithm for google cloud KMS: %s", params.Algorithm)
	}

	if !compatibleGCPAlgorithm(spec.Spec, result.Algorithm) {
		return Key{}, fmt.Errorf("google cloud KMS returned a different algorithm: expected %s, got %s", spec.Spec.String(), result.Algorithm.String())
	}

	signer := &gcpSigner{
		client:     p.client,
		keyVersion: result.Name,
		algorithm:  spec,
	}
	return Key{
		KID:       params.KID,
		Algorithm: params.Algorithm,
		Signer:    signer,
	}, nil
}

func (p *GcpProvider) Name() string {
	return "gcp_kms"
}

func (p *GcpProvider) SupportedAlgorithms() []string {
	algorithms := make([]string, 0, len(SupportedGcpAlgorithms))
	for name := range SupportedGcpAlgorithms {
		algorithms = append(algorithms, name)
	}
	return algorithms
}

func compatibleGCPAlgorithm(expected, actual kmspb.CryptoKeyVersion_CryptoKeyVersionAlgorithm) bool {
	if expected == actual {
		return true
	}
	switch expected {
	case kmspb.CryptoKeyVersion_RSA_SIGN_PKCS1_2048_SHA256:
		return actual == kmspb.CryptoKeyVersion_RSA_SIGN_PKCS1_3072_SHA256 || actual == kmspb.CryptoKeyVersion_RSA_SIGN_PKCS1_4096_SHA256
	case kmspb.CryptoKeyVersion_RSA_SIGN_PSS_2048_SHA256:
		return actual == kmspb.CryptoKeyVersion_RSA_SIGN_PSS_3072_SHA256 || actual == kmspb.CryptoKeyVersion_RSA_SIGN_PSS_4096_SHA256
	}
	return false
}

var crc32cTable = crc32.MakeTable(crc32.Castagnoli)
