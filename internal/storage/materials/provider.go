/*
 * Copyright (c) 2026. Mikhail Kulik.
 *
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

package materials

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	entryrepo "github.com/mikhail5545/wasmforge/internal/database/storage/crypto/entry"
	materialrepo "github.com/mikhail5545/wasmforge/internal/database/storage/crypto/material"
	"github.com/mikhail5545/wasmforge/internal/database/uow"
	entrymodel "github.com/mikhail5545/wasmforge/internal/models/storage/crypto/entry"
	materialmodel "github.com/mikhail5545/wasmforge/internal/models/storage/crypto/material"
	"github.com/mikhail5545/wasmforge/internal/security/encryption"
	"github.com/mikhail5545/wasmforge/internal/storage/core"
	validationutil "github.com/mikhail5545/wasmforge/internal/util/validation"
	"go.uber.org/zap"
)

type (
	LoadMaterialParams struct {
		MaterialID *uuid.UUID
		KID        *string
	}

	LoadedMaterials struct {
		ProjectID uuid.UUID
		Materials []LoadedMaterial
	}

	LoadedMaterial struct {
		Material MaterialInfo
		Entries  []MaterialEntry
	}

	MaterialEntry struct {
		ID         uuid.UUID
		MaterialID uuid.UUID
		Info       core.ObjectInfo
		EntryType  entrymodel.CryptoMaterialEntryType
		Encrypted  bool
		Algorithm  *string
		Details    *string
		Reader     io.Reader
	}

	ProviderParams struct {
		Uow               uow.UnitOfWork
		Transactor        uow.Transactor
		EncryptionService encryption.Service
		ObjectStore       core.ObjectStore
	}
)

// Provider manages the crypto material loading from the storage provider.
type Provider interface {
	LoadMaterial(ctx context.Context, params LoadMaterialParams) (LoadedMaterial, error)
	LoadMaterials(ctx context.Context, projectID uuid.UUID) (LoadedMaterials, error)
}

type provider struct {
	objectStore       core.ObjectStore
	uow               uow.UnitOfWork
	transactor        uow.Transactor
	encryptionService encryption.Service
	logger            *zap.Logger
}

func NewProvider(params ProviderParams, logger *zap.Logger) (Provider, error) {
	if params.ObjectStore == nil {
		return nil, fmt.Errorf("object store is required")
	}
	if params.Uow == nil {
		return nil, fmt.Errorf("unit of work is required")
	}
	if params.Transactor == nil {
		return nil, fmt.Errorf("transactor is required")
	}
	return &provider{
		objectStore:       params.ObjectStore,
		uow:               params.Uow,
		transactor:        params.Transactor,
		encryptionService: params.EncryptionService,
		logger:            logger.Named("materials-provider"),
	}, nil
}

func (p *provider) LoadMaterial(ctx context.Context, params LoadMaterialParams) (LoadedMaterial, error) {
	if err := params.Validate(); err != nil {
		return LoadedMaterial{}, core.NewInvalidInputError(err)
	}

	id, err := disambiguateMaterialIdentifier(params)
	if err != nil {
		return LoadedMaterial{}, err
	}

	material, err := p.uow.CryptoMaterials().Get(ctx, id)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return LoadedMaterial{}, core.NewObjectNotFoundError("material not found")
		}
		p.logger.Error("failed to get material", zap.Error(err))
		return LoadedMaterial{}, fmt.Errorf("failed to load material: %w", err)
	}

	entries, err := p.uow.CryptoEntries().UnpaginatedList(ctx, entryrepo.WithMaterialIDs(material.ID))
	if err != nil {
		p.logger.Error("failed to list entries", zap.String("material_id", material.ID.String()), zap.Error(err))
		return LoadedMaterial{}, fmt.Errorf("failed to list entries: %w", err)
	}
	if len(entries) == 0 {
		return LoadedMaterial{}, core.NewObjectNotFoundError("no entries found")
	}

	loaded := LoadedMaterial{
		Material: MaterialInfo{
			ID:                 material.ID,
			Name:               material.Name,
			KeyID:              material.KeyID,
			Kind:               material.Kind,
			ProjectID:          material.ProjectID,
			HasPrivateMaterial: material.HasPrivateMaterial,
			Encrypted:          material.Encrypted,
			StorageProvider:    material.StorageProvider,
		},
		Entries: make([]MaterialEntry, 0, len(entries)),
	}

	for _, entry := range entries {
		ref := core.ObjectRef{
			Bucket: core.BucketCryptoMaterials,
			Key:    entry.Key,
		}
		entryRaw, info, err := p.objectStore.Get(ctx, ref)
		if err != nil {
			p.logger.Error("failed to get entry from storage", zap.String("material_id", material.ID.String()), zap.Error(err))
			return LoadedMaterial{}, fmt.Errorf("failed to get entry from storage: %w", err)
		}
		info.Checksum = entry.Checksum
		data, err := p.readEntry(ctx, entryRaw, entry)
		if err != nil {
			return LoadedMaterial{}, err
		}

		loaded.Entries = append(loaded.Entries, MaterialEntry{
			MaterialID: material.ID,
			Info:       info,
			EntryType:  entry.EntryType,
			Encrypted:  entry.WrappedDEK != nil,
			Algorithm:  entry.Algorithm,
			Details:    entry.Details,
			Reader:     bytes.NewReader(data),
		})
	}

	return loaded, nil
}

func (p *provider) LoadMaterials(ctx context.Context, projectID uuid.UUID) (LoadedMaterials, error) {
	materials, err := p.uow.CryptoMaterials().UnpaginatedList(ctx, materialrepo.WithProjectIDs(projectID))
	if err != nil {
		p.logger.Error("failed to list materials", zap.Error(err))
		return LoadedMaterials{}, fmt.Errorf("failed to list materials: %w", err)
	}
	if len(materials) == 0 {
		return LoadedMaterials{}, nil
	}
	materialIDs := make([]uuid.UUID, 0, len(materials))
	for _, material := range materials {
		materialIDs = append(materialIDs, material.ID)
	}
	entries, err := p.uow.CryptoEntries().UnpaginatedList(ctx, entryrepo.WithMaterialIDs(materialIDs...))
	if err != nil {
		p.logger.Error("failed to list entries for materials", zap.Error(err))
		return LoadedMaterials{}, fmt.Errorf("failed to list entries for materials: %w", err)
	}
	if len(entries) == 0 {
		return LoadedMaterials{}, core.NewObjectNotFoundError("no entries found")
	}

	materialIDToEntries := make(map[uuid.UUID][]*entrymodel.CryptoMaterialEntry)
	for i, entry := range entries {
		materialIDToEntries[entry.MaterialID] = append(materialIDToEntries[entry.MaterialID], entries[i])
	}
	materialsMap := make(map[uuid.UUID]*materialmodel.CryptoMaterial)
	for _, material := range materials {
		materialsMap[material.ID] = material
	}
	loadedMaterials := LoadedMaterials{
		ProjectID: projectID,
		Materials: make([]LoadedMaterial, 0, len(materials)),
	}

	for materialID, entries := range materialIDToEntries {
		material := materialsMap[materialID]
		loaded := LoadedMaterial{
			Material: MaterialInfo{
				ID:                 material.ID,
				Name:               material.Name,
				KeyID:              material.KeyID,
				Kind:               material.Kind,
				ProjectID:          material.ProjectID,
				HasPrivateMaterial: material.HasPrivateMaterial,
				Encrypted:          material.Encrypted,
				StorageProvider:    material.StorageProvider,
			},
			Entries: make([]MaterialEntry, 0, len(entries)),
		}

		for _, entry := range entries {
			ref := core.ObjectRef{
				Bucket: core.BucketCryptoMaterials,
				Key:    entry.Key,
			}
			entryRaw, info, err := p.objectStore.Get(ctx, ref)
			if err != nil {
				p.logger.Error("failed to get entry from storage", zap.String("material_id", entry.MaterialID.String()), zap.Error(err))
				return LoadedMaterials{}, fmt.Errorf("failed to get entry from storage: %w", err)
			}
			info.Checksum = entry.Checksum
			data, err := p.readEntry(ctx, entryRaw, entry)
			if err != nil {
				return LoadedMaterials{}, err
			}

			loaded.Entries = append(loaded.Entries, MaterialEntry{
				MaterialID: material.ID,
				Info:       info,
				EntryType:  entry.EntryType,
				Encrypted:  entry.WrappedDEK != nil,
				Algorithm:  entry.Algorithm,
				Details:    entry.Details,
				Reader:     bytes.NewReader(data),
			})
		}
		loadedMaterials.Materials = append(loadedMaterials.Materials, loaded)
	}
	return loadedMaterials, nil
}

// readEntry materializes the object before returning from the provider. The
// object-store reader must be closed here; returning it would expose a reader
// backed by an already-closed file after LoadMaterial returns.
func (p *provider) readEntry(ctx context.Context, raw io.ReadCloser, entry *entrymodel.CryptoMaterialEntry) ([]byte, error) {
	defer func() {
		if err := raw.Close(); err != nil {
			p.logger.Error("failed to close entry", zap.String("entry_id", entry.ID.String()), zap.Error(err))
		}
	}()
	if entry.WrappedDEK != nil {
		data, err := p.decryptEntry(ctx, raw, entry)
		if err != nil {
			return nil, err
		}
		return io.ReadAll(data)
	}
	data, err := io.ReadAll(raw)
	if err != nil {
		return nil, fmt.Errorf("failed to read entry: %w", err)
	}
	return data, nil
}

func (p *provider) decryptEntry(ctx context.Context, enc io.ReadCloser, entry *entrymodel.CryptoMaterialEntry) (io.Reader, error) {
	if entry.WrappedDEK == nil || entry.EncryptionNonce == nil || entry.EncryptionAlgorithm == nil || entry.EncryptionProvider == nil {
		return nil, fmt.Errorf("incomplete encryption metadata")
	}
	if p.encryptionService == nil {
		return nil, fmt.Errorf("encryption service is not configured")
	}
	raw, err := io.ReadAll(enc)
	if err != nil {
		p.logger.Error("failed to decrypt entry", zap.String("material_id", entry.ID.String()), zap.Error(err))
		return nil, fmt.Errorf("failed to decrypt entry: %w", err)
	}
	metadata := make(map[string]any)
	if len(entry.EncryptionProviderMetadata) > 0 {
		if err := json.Unmarshal(entry.EncryptionProviderMetadata, &metadata); err != nil {
			p.logger.Error("failed to unmarshal metadata", zap.String("material_id", entry.ID.String()), zap.Error(err))
			return nil, fmt.Errorf("failed to unmarshal metadata: %w", err)
		}
	}
	envelope := encryption.Envelope{
		Ciphertext:       raw,
		WrappedDEK:       []byte(*entry.WrappedDEK),
		Nonce:            []byte(*entry.EncryptionNonce),
		Algorithm:        *entry.EncryptionAlgorithm,
		Provider:         *entry.EncryptionProvider,
		ProviderMetadata: metadata,
	}
	dek, err := p.encryptionService.Decrypt(ctx, envelope)
	if err != nil {
		p.logger.Error("failed to decrypt entry", zap.String("material_id", entry.ID.String()), zap.Error(err))
		return nil, fmt.Errorf("failed to decrypt entry: %w", err)
	}
	return bytes.NewReader(dek), nil
}

func disambiguateMaterialIdentifier(params LoadMaterialParams) (materialrepo.FilterOption, error) {
	if params.MaterialID != nil {
		return materialrepo.WithIDs(*params.MaterialID), nil
	}
	if params.KID != nil {
		return materialrepo.WithKeyIDs(*params.KID), nil
	}
	return nil, core.NewInvalidInputError("either MaterialID or KID must be provided")
}

func (p LoadMaterialParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.MaterialID, validation.By(validationutil.ValidateUUIDv7), validation.When(
			p.KID == nil, validation.Required,
		)),
		validation.Field(&p.KID, validation.Length(3, 300), validation.When(
			p.MaterialID == nil, validation.Required,
		)),
	)
}
