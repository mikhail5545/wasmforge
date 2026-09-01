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
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	entrymodel "github.com/mikhail5545/wasmforge/internal/models/storage/crypto/entry"
	materialmodel "github.com/mikhail5545/wasmforge/internal/models/storage/crypto/material"
	"github.com/mikhail5545/wasmforge/internal/storage/core"
	"github.com/mikhail5545/wasmforge/internal/storage/materials"
	"github.com/stretchr/testify/require"
)

type providerStub struct{ loaded materials.LoadedMaterial }

func (p providerStub) LoadMaterial(context.Context, materials.LoadMaterialParams) (materials.LoadedMaterial, error) {
	return p.loaded, nil
}

func (providerStub) LoadMaterials(context.Context, uuid.UUID) (materials.LoadedMaterials, error) {
	panic("not used")
}

func TestManagerResolvesSupportedJWTAlgorithms(t *testing.T) {
	tests := []struct {
		name      string
		algorithm string
		family    string
		private   func(t *testing.T) (any, any)
	}{
		{name: "rsa", algorithm: "RS256", family: "RSA", private: rsaPairPEM},
		{name: "ecdsa", algorithm: "ES256", family: "ECDSA", private: ecdsaPairPEM},
		{name: "ed25519", algorithm: "EdDSA", family: "Ed25519", private: ed25519PairPEM},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			private, public := tt.private(t)
			privatePEM := encodePrivate(private)
			publicPEM := encodePublic(public)
			family := tt.family
			manager, err := NewManager(providerFor("kid", privatePEM, publicPEM, &family), nil)
			require.NoError(t, err)

			pair, err := manager.Resolve(context.Background(), ResolveParams{KID: "kid", Algorithm: tt.algorithm})
			require.NoError(t, err)
			require.NotNil(t, pair.PublicKey)
			require.NotNil(t, pair.PrivateKey)
		})
	}
}

func TestManagerResolvesCertificateAsPublicEntry(t *testing.T) {
	private, public := rsaPairPEM(t)
	certPEM := certificatePEM(t, public.(*rsa.PublicKey), private.(*rsa.PrivateKey))
	family := "RSA"
	manager, err := NewManager(providerFor("kid", encodePrivate(private), certPEM, &family), nil)
	require.NoError(t, err)

	pair, err := manager.Resolve(context.Background(), ResolveParams{KID: "kid", Algorithm: "PS256"})
	require.NoError(t, err)
	require.IsType(t, &rsa.PublicKey{}, pair.PublicKey)
}

func TestManagerDerivesPublicKeyWhenOnlyPrivateEntryExists(t *testing.T) {
	private, _ := ecdsaPairPEM(t)
	family := "ECDSA"
	manager, err := NewManager(providerFor("kid", encodePrivate(private), "", &family), nil)
	require.NoError(t, err)

	pair, err := manager.Resolve(context.Background(), ResolveParams{KID: "kid", Algorithm: "ES256"})
	require.NoError(t, err)
	require.NotNil(t, pair.PublicKey)
}

func TestManagerFindsEntriesInACombinedPEMObject(t *testing.T) {
	private, public := rsaPairPEM(t)
	combined := encodePrivate(private) + encodePublic(public)
	family := "RSA"
	manager, err := NewManager(providerFor("kid", combined, combined, &family), nil)
	require.NoError(t, err)

	_, err = manager.Resolve(context.Background(), ResolveParams{KID: "kid", Algorithm: "RS256"})
	require.NoError(t, err)
}

func TestManagerRejectsAlgorithmAndPairMismatches(t *testing.T) {
	rsaPrivate, rsaPublic := rsaPairPEM(t)
	family := "RSA"
	manager, err := NewManager(providerFor("kid", encodePrivate(rsaPrivate), encodePublic(rsaPublic), &family), nil)
	require.NoError(t, err)

	_, err = manager.Resolve(context.Background(), ResolveParams{KID: "kid", Algorithm: "ES256"})
	var mismatch *AlgorithmMismatchError
	require.ErrorAs(t, err, &mismatch)

	otherPrivate, _ := rsaPairPEM(t)
	manager, err = NewManager(providerFor("kid", encodePrivate(otherPrivate), encodePublic(rsaPublic), &family), nil)
	require.NoError(t, err)
	_, err = manager.Resolve(context.Background(), ResolveParams{KID: "kid", Algorithm: "RS256"})
	require.ErrorContains(t, err, "do not form a pair")
}

func providerFor(kid string, privatePEM, publicPEM string, family *string) providerStub {
	entries := []materials.MaterialEntry{{
		EntryType: entrymodel.CryptoMaterialEntryTypePrivateKey,
		Info:      core.ObjectInfo{SizeBytes: int64(len(privatePEM))},
		Reader:    bytes.NewReader([]byte(privatePEM)),
		Algorithm: family,
	}}
	if publicPEM != "" {
		entryType := entrymodel.CryptoMaterialEntryTypePublicKey
		if strings.Contains(publicPEM, "BEGIN CERTIFICATE") {
			entryType = entrymodel.CryptoMaterialEntryTypeCertificate
		}
		entries = append(entries, materials.MaterialEntry{
			EntryType: entryType,
			Info:      core.ObjectInfo{SizeBytes: int64(len(publicPEM))},
			Reader:    bytes.NewReader([]byte(publicPEM)),
			Algorithm: family,
		})
	}
	return providerStub{loaded: materials.LoadedMaterial{
		Material: materials.MaterialInfo{KeyID: &kid, Kind: materialmodel.CryptoMaterialKindKeyPair},
		Entries:  entries,
	}}
}

func rsaPairPEM(t *testing.T) (any, any) {
	key, err := rsa.GenerateKey(rand.Reader, 1024)
	require.NoError(t, err)
	return key, &key.PublicKey
}

func ecdsaPairPEM(t *testing.T) (any, any) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	return key, &key.PublicKey
}

func ed25519PairPEM(t *testing.T) (any, any) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	return private, public
}

func encodePrivate(key any) string {
	var data []byte
	var blockType string
	switch key := key.(type) {
	case *rsa.PrivateKey:
		data = x509.MarshalPKCS1PrivateKey(key)
		blockType = "RSA PRIVATE KEY"
	case *ecdsa.PrivateKey:
		data, _ = x509.MarshalECPrivateKey(key)
		blockType = "EC PRIVATE KEY"
	case ed25519.PrivateKey:
		data, _ = x509.MarshalPKCS8PrivateKey(key)
		blockType = "PRIVATE KEY"
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: data}))
}

func encodePublic(key any) string {
	data, _ := x509.MarshalPKIXPublicKey(key)
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: data}))
}

func certificatePEM(t *testing.T, public *rsa.PublicKey, private *rsa.PrivateKey) string {
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "test"},
		NotBefore:    time.Now().Add(-time.Minute),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, public, private)
	require.NoError(t, err)
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}
