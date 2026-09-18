package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"testing"
	"time"

	"github.com/google/uuid"
	configmodel "github.com/mikhail5545/wasmforge/internal/models/proxy/config"
	entrymodel "github.com/mikhail5545/wasmforge/internal/models/storage/crypto/entry"
	materialmodel "github.com/mikhail5545/wasmforge/internal/models/storage/crypto/material"
	"github.com/mikhail5545/wasmforge/internal/storage/materials"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type providerStub struct {
	loaded materials.LoadedMaterial
	params materials.LoadMaterialParams
}

func (p *providerStub) LoadMaterial(_ context.Context, params materials.LoadMaterialParams) (materials.LoadedMaterial, error) {
	p.params = params
	return p.loaded, nil
}

func (*providerStub) LoadMaterials(context.Context, uuid.UUID) (materials.LoadedMaterials, error) {
	return materials.LoadedMaterials{}, nil
}

func TestLoadTLSConfigUsesAssociatedCryptoMaterial(t *testing.T) {
	certPEM, keyPEM := testCertificate(t)
	materialID := uuid.Must(uuid.NewV7())
	provider := &providerStub{loaded: materials.LoadedMaterial{
		Material: materials.MaterialInfo{
			ID:   materialID,
			Kind: materialmodel.CryptoMaterialKindKeyPair,
		},
		Entries: []materials.MaterialEntry{
			{ID: uuid.Must(uuid.NewV7()), EntryType: entrymodel.CryptoMaterialEntryTypeCertificate, Reader: bytes.NewReader(certPEM)},
			{ID: uuid.Must(uuid.NewV7()), EntryType: entrymodel.CryptoMaterialEntryTypePrivateKey, Reader: bytes.NewReader(keyPEM)},
		},
	}}

	svc := &Service{materialProvider: provider, logger: zap.NewNop()}
	cfg := &configmodel.Config{TLSMaterialID: &materialID}

	tlsConfig, err := svc.loadTLSConfig(context.Background(), cfg)
	require.NoError(t, err)
	require.Len(t, tlsConfig.Certificates, 1)
	require.Equal(t, &materialID, provider.params.MaterialID)
}

func testCertificate(t *testing.T) ([]byte, []byte) {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "localhost"},
		NotBefore:    now.Add(-time.Minute),
		NotAfter:     now.Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	return certPEM, keyPEM
}
