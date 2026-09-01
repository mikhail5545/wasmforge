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

// Package key resolves asymmetric key pairs stored by the crypto-material
// storage subsystem. It deliberately knows nothing about database models or
// object-store paths; those details belong to storage/materials.Provider.
package key

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"io"
	"strings"

	entrymodel "github.com/mikhail5545/wasmforge/internal/models/storage/crypto/entry"
	materialmodel "github.com/mikhail5545/wasmforge/internal/models/storage/crypto/material"
	"github.com/mikhail5545/wasmforge/internal/security"
	"github.com/mikhail5545/wasmforge/internal/storage/materials"
	"go.uber.org/zap"
)

// Pair is the resolved key material for one KID. PublicKey and PrivateKey
// use the standard crypto interfaces so callers are not coupled to RSA.
// PrivateKey is nil for public-only resolution.
type Pair struct {
	KID        string
	Algorithm  string
	PublicKey  crypto.PublicKey
	PrivateKey crypto.PrivateKey
}

type ResolveParams struct {
	KID       string
	Algorithm string // JWT algorithm, for example RS256 or ES256.
}

// Manager resolves keys from crypto-material storage.
type Manager interface {
	Resolve(ctx context.Context, params ResolveParams) (Pair, error)
	GetPublicKey(ctx context.Context, kid string, algorithm ...string) (crypto.PublicKey, error)
	GetPrivateKey(ctx context.Context, kid string, algorithm ...string) (crypto.PrivateKey, error)
}

type manager struct {
	provider materials.Provider
	logger   *zap.Logger
}

func NewManager(provider materials.Provider, logger *zap.Logger) (Manager, error) {
	if provider == nil {
		return nil, fmt.Errorf("crypto material provider is required")
	}
	if logger == nil {
		logger = zap.NewNop()
	}
	return &manager{provider: provider, logger: logger.Named("security-key-manager")}, nil
}

// New is a short constructor for callers that prefer package-level names.
func New(provider materials.Provider, logger *zap.Logger) (Manager, error) {
	return NewManager(provider, logger)
}

func (m *manager) GetPublicKey(ctx context.Context, kid string, algorithms ...string) (crypto.PublicKey, error) {
	pair, err := m.Resolve(ctx, ResolveParams{KID: kid, Algorithm: first(algorithms)})
	if err != nil {
		return nil, err
	}
	return pair.PublicKey, nil
}

func (m *manager) GetPrivateKey(ctx context.Context, kid string, algorithms ...string) (crypto.PrivateKey, error) {
	pair, err := m.Resolve(ctx, ResolveParams{KID: kid, Algorithm: first(algorithms)})
	if err != nil {
		return nil, err
	}
	if pair.PrivateKey == nil {
		return nil, NewPrivateKeyUnavailableError(kid)
	}
	return pair.PrivateKey, nil
}

func (m *manager) Resolve(ctx context.Context, params ResolveParams) (Pair, error) {
	if strings.TrimSpace(params.KID) == "" {
		return Pair{}, security.NewInvalidInputError("key ID is required")
	}

	loaded, err := m.provider.LoadMaterial(ctx, materials.LoadMaterialParams{KID: &params.KID})
	if err != nil {
		return Pair{}, fmt.Errorf("load key material %q: %w", params.KID, err)
	}
	if loaded.Material.Kind != materialmodel.CryptoMaterialKindKeyPair {
		return Pair{}, security.NewInvalidMaterialKindError(fmt.Sprintf("expected key pair, got %s", loaded.Material.Kind))
	}

	var privateKey crypto.PrivateKey
	var publicKey crypto.PublicKey
	var privateFamily, publicFamily string
	for _, entry := range loaded.Entries {
		data, readErr := readEntry(entry)
		if readErr != nil {
			return Pair{}, fmt.Errorf("read %s entry: %w", entry.EntryType, readErr)
		}
		switch entry.EntryType {
		case entrymodel.CryptoMaterialEntryTypePrivateKey:
			if privateKey != nil {
				return Pair{}, fmt.Errorf("key material %q contains multiple private keys", params.KID)
			}
			privateKey, privateFamily, err = parsePrivateKey(data)
		case entrymodel.CryptoMaterialEntryTypePublicKey:
			if publicKey != nil {
				return Pair{}, fmt.Errorf("key material %q contains multiple public keys", params.KID)
			}
			publicKey, publicFamily, err = parsePublicKey(data)
		case entrymodel.CryptoMaterialEntryTypeCertificate:
			if publicKey != nil {
				return Pair{}, fmt.Errorf("key material %q contains multiple public entries", params.KID)
			}
			publicKey, publicFamily, err = parseCertificatePublicKey(data)
		default:
			return Pair{}, fmt.Errorf("unsupported key-pair entry type %q", entry.EntryType)
		}
		if err != nil {
			return Pair{}, fmt.Errorf("parse %s entry: %w", entry.EntryType, err)
		}
		if entry.Algorithm != nil && strings.TrimSpace(*entry.Algorithm) != "" && strings.ToUpper(strings.TrimSpace(*entry.Algorithm)) != "UNKNOWN" {
			parsedFamily := privateFamily
			if entry.EntryType != entrymodel.CryptoMaterialEntryTypePrivateKey {
				parsedFamily = publicFamily
			}
			if normalizeFamily(*entry.Algorithm) != parsedFamily {
				return Pair{}, fmt.Errorf("entry algorithm %q does not match parsed %s key", *entry.Algorithm, parsedFamily)
			}
		}
	}

	if privateKey == nil {
		return Pair{}, NewPrivateKeyUnavailableError(params.KID)
	}
	derivedPublic, err := publicFromPrivate(privateKey)
	if err != nil {
		return Pair{}, fmt.Errorf("derive public key: %w", err)
	}
	if publicKey == nil {
		publicKey = derivedPublic
		publicFamily = keyFamily(publicKey)
	}
	if !samePublicKey(derivedPublic, publicKey) {
		return Pair{}, fmt.Errorf("public and private keys do not form a pair")
	}
	if privateFamily == "" {
		privateFamily = keyFamily(privateKey)
	}
	if publicFamily == "" {
		publicFamily = keyFamily(publicKey)
	}
	if privateFamily != publicFamily {
		return Pair{}, fmt.Errorf("public and private key algorithms differ: %s and %s", publicFamily, privateFamily)
	}
	if params.Algorithm != "" && !algorithmMatchesKey(params.Algorithm, publicKey) {
		return Pair{}, NewAlgorithmMismatchError(params.KID, params.Algorithm, publicFamily)
	}

	m.logger.Debug("resolved key pair", zap.String("kid", params.KID), zap.String("algorithm", params.Algorithm), zap.String("key_family", publicFamily))
	return Pair{KID: params.KID, Algorithm: params.Algorithm, PublicKey: publicKey, PrivateKey: privateKey}, nil
}

func first(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func readEntry(entry materials.MaterialEntry) ([]byte, error) {
	if entry.Reader == nil {
		return nil, fmt.Errorf("entry reader is nil")
	}
	if entry.Info.SizeBytes > 0 {
		data, err := io.ReadAll(io.LimitReader(entry.Reader, entry.Info.SizeBytes+1))
		if err != nil {
			return nil, err
		}
		if int64(len(data)) > entry.Info.SizeBytes {
			return nil, fmt.Errorf("entry exceeds recorded size")
		}
		return data, nil
	}
	return io.ReadAll(entry.Reader)
}

func parsePrivateKey(data []byte) (crypto.PrivateKey, string, error) {
	block, err := findPEMBlock(data, "RSA PRIVATE KEY", "EC PRIVATE KEY", "PRIVATE KEY")
	if err != nil {
		return nil, "", err
	}
	var key any
	switch block.Type {
	case "RSA PRIVATE KEY":
		key, err = x509.ParsePKCS1PrivateKey(block.Bytes)
	case "EC PRIVATE KEY":
		key, err = x509.ParseECPrivateKey(block.Bytes)
	case "PRIVATE KEY":
		key, err = x509.ParsePKCS8PrivateKey(block.Bytes)
	default:
		return nil, "", fmt.Errorf("unsupported private-key PEM block %q", block.Type)
	}
	if err != nil {
		return nil, "", err
	}
	if _, err := publicFromPrivate(key); err != nil {
		return nil, "", err
	}
	return key, keyFamily(key), nil
}

func parsePublicKey(data []byte) (crypto.PublicKey, string, error) {
	block, err := findPEMBlock(data, "PUBLIC KEY", "RSA PUBLIC KEY")
	if err != nil {
		return nil, "", err
	}
	var key crypto.PublicKey
	switch block.Type {
	case "PUBLIC KEY":
		key, err = x509.ParsePKIXPublicKey(block.Bytes)
	case "RSA PUBLIC KEY":
		key, err = x509.ParsePKCS1PublicKey(block.Bytes)
	default:
		return nil, "", fmt.Errorf("unsupported public-key PEM block %q", block.Type)
	}
	if err != nil {
		return nil, "", err
	}
	family := keyFamily(key)
	if family == "" {
		return nil, "", fmt.Errorf("unsupported public-key type %T", key)
	}
	return key, family, nil
}

func parseCertificatePublicKey(data []byte) (crypto.PublicKey, string, error) {
	block, err := findPEMBlock(data, "CERTIFICATE")
	if err != nil {
		return nil, "", err
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, "", err
	}
	family := keyFamily(cert.PublicKey)
	if family == "" {
		return nil, "", fmt.Errorf("unsupported certificate public-key type %T", cert.PublicKey)
	}
	return cert.PublicKey, family, nil
}

func findPEMBlock(data []byte, wanted ...string) (*pem.Block, error) {
	wantedSet := make(map[string]struct{}, len(wanted))
	for _, blockType := range wanted {
		wantedSet[blockType] = struct{}{}
	}
	for len(strings.TrimSpace(string(data))) > 0 {
		block, rest := pem.Decode(data)
		if block == nil {
			return nil, fmt.Errorf("PEM block not found")
		}
		if _, ok := wantedSet[block.Type]; ok {
			return block, nil
		}
		data = rest
	}
	return nil, fmt.Errorf("PEM block not found")
}

func publicFromPrivate(key crypto.PrivateKey) (crypto.PublicKey, error) {
	switch key := key.(type) {
	case *rsa.PrivateKey:
		return &key.PublicKey, nil
	case *ecdsa.PrivateKey:
		return &key.PublicKey, nil
	case ed25519.PrivateKey:
		return key.Public().(ed25519.PublicKey), nil
	default:
		return nil, fmt.Errorf("unsupported private-key type %T", key)
	}
}

func keyFamily(key any) string {
	switch key.(type) {
	case *rsa.PrivateKey, *rsa.PublicKey:
		return "RSA"
	case *ecdsa.PrivateKey, *ecdsa.PublicKey:
		return "ECDSA"
	case ed25519.PrivateKey, ed25519.PublicKey:
		return "Ed25519"
	default:
		return ""
	}
}

func algorithmMatchesFamily(algorithm, family string) bool {
	switch strings.ToUpper(algorithm) {
	case "RS256", "RS384", "RS512", "PS256", "PS384", "PS512":
		return family == "RSA"
	case "ES256":
		return family == "ECDSA"
	case "ES384", "ES512":
		return family == "ECDSA"
	case "EDDSA":
		return family == "Ed25519"
	default:
		return false
	}
}

func algorithmMatchesKey(algorithm string, publicKey crypto.PublicKey) bool {
	if !algorithmMatchesFamily(algorithm, keyFamily(publicKey)) {
		// Also allow the storage family as an explicit resolver constraint.
		switch strings.ToUpper(strings.TrimSpace(algorithm)) {
		case "RSA", "ECDSA", "EC", "ED25519":
			return normalizeFamily(algorithm) == keyFamily(publicKey)
		default:
			return false
		}
	}
	if ecdsaKey, ok := publicKey.(*ecdsa.PublicKey); ok {
		curve := ecdsaKey.Curve.Params().Name
		switch strings.ToUpper(algorithm) {
		case "ES256":
			return curve == elliptic.P256().Params().Name
		case "ES384":
			return curve == elliptic.P384().Params().Name
		case "ES512":
			return curve == elliptic.P521().Params().Name
		}
	}
	return true
}

func normalizeFamily(family string) string {
	switch strings.ToUpper(strings.TrimSpace(family)) {
	case "RSA":
		return "RSA"
	case "ECDSA", "EC":
		return "ECDSA"
	case "ED25519", "EDDSA":
		return "Ed25519"
	default:
		return strings.TrimSpace(family)
	}
}

func samePublicKey(left, right crypto.PublicKey) bool {
	leftDER, leftErr := x509.MarshalPKIXPublicKey(left)
	rightDER, rightErr := x509.MarshalPKIXPublicKey(right)
	if leftErr != nil || rightErr != nil {
		return false
	}
	return string(leftDER) == string(rightDER)
}
