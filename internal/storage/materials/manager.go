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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"os"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	entryrepo "github.com/mikhail5545/wasmforge/internal/database/storage/crypto/entry"
	materialrepo "github.com/mikhail5545/wasmforge/internal/database/storage/crypto/material"
	"github.com/mikhail5545/wasmforge/internal/database/uow"
	entrymodel "github.com/mikhail5545/wasmforge/internal/models/storage/crypto/entry"
	materialmodel "github.com/mikhail5545/wasmforge/internal/models/storage/crypto/material"
	"github.com/mikhail5545/wasmforge/internal/security/encryption"
	"github.com/mikhail5545/wasmforge/internal/storage/core"
	"go.uber.org/zap"
	"gorm.io/datatypes"
)

type (
	UploadFromMultipartParams struct {
		UploadName string
		ProjectID  uuid.UUID
		KeyID      *string
		Parts      []UploadFromMultipartPart
	}

	UploadFromMultipartPart struct {
		Name      string
		File      *multipart.FileHeader
		SizeBytes int64
		Metadata  map[string]any
	}

	UploadFromPathParams struct {
		UploadName string
		ProjectID  uuid.UUID
		KeyID      *string
		Parts      []UploadFromPathPart
	}

	UploadFromPathPart struct {
		Name      string
		Source    string
		SizeBytes int64
		Metadata  map[string]any
	}

	UploadFromBytesParams struct {
		UploadName string
		ProjectID  uuid.UUID
		KeyID      *string
		Parts      []UploadFromBytesPart
	}

	UploadFromBytesPart struct {
		Name      string
		Data      []byte
		SizeBytes int64
		Metadata  map[string]any
	}

	UploadParams struct {
		UploadName string
		ProjectID  uuid.UUID
		KeyID      *string
		Parts      []UploadPart
	}

	UploadPart struct {
		Name      string
		Reader    io.Reader
		SizeBytes int64
		Metadata  map[string]any
	}

	Config struct {
		DataRoot           string
		MaxUploadSizeBytes int64
	}

	MaterialInfo struct {
		ID                 uuid.UUID
		Name               string
		KeyID              *string
		Kind               materialmodel.CryptoMaterialKind
		ProjectID          uuid.UUID
		Entries            int
		HasPrivateMaterial bool
		Encrypted          bool
		StorageProvider    core.Provider
	}

	ManagerParams struct {
		Uow               uow.UnitOfWork
		Transactor        uow.Transactor
		ObjectStore       core.ObjectStore
		EncryptionService encryption.Service
	}
)

// Manager manages the whole process of crypto material uploads and validation.
// It provides multiple entry points for different upload sources, such as multipart form data, raw bytes, or file paths,
// but all of them will be converted into a common format with readers and passed to the main Upload method.
// Currently supported uploads are:
//
//   - Public cert: single cert file, unencrypted
//   - Key Pair: single CA pair (matching certificate + private key) or 1 private and 1 public key (total 2 files, encrypted)
//   - CA Bundle: multiple certificates, no keys, all CAs, no private material, unencrypted
//   - Trust Bundle: multiple certificates, no keys, not all CAs, no private material, unencrypted
type Manager interface {
	// UploadFromMultipart wraps Upload and creates readers from provided [UploadFromMultipartPart.File] entries.
	UploadFromMultipart(ctx context.Context, params UploadFromMultipartParams) (MaterialInfo, error)
	// UploadFromBytes wraps Upload and creates readers from provided [UploadFromBytesPart.Data] entries.
	UploadFromBytes(ctx context.Context, params UploadFromBytesParams) (MaterialInfo, error)
	// UploadFromPath wraps Upload and creates readers from provided [UploadFromPathPart.Source] entries.
	UploadFromPath(ctx context.Context, params UploadFromPathParams) (MaterialInfo, error)
	// Upload manages the whole process of the certificates upload. It can handle the upload of
	// multiple files for different kinds of crypto material record. For example, [materialmodel.CryptoMaterialKindPublicCert] (1 cert file, unencrypted),
	// [materialmodel.CryptoMaterialKindKeyPair] (1 cert file + 1 private key file, encrypted), [materialmodel.CryptoMaterialKindTrustBundle]
	// (multiple cert files, unencrypted), etc.
	//
	// For multiple input files, the caller should provide a list of files with metadata in the [UploadParams.Parts].
	// Each file will be saved as a temp file and validated by the [Validator].
	//
	// Upload cycle: temporary file(s) -> validation -> move file(s) to permanent location -> determinicstic processing (db entries)
	Upload(ctx context.Context, params UploadParams) (MaterialInfo, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type manager struct {
	cfg               Config
	objectStore       core.ObjectStore
	encryptionService encryption.Service
	validator         *Validator
	uow               uow.UnitOfWork
	transactor        uow.Transactor
	logger            *zap.Logger
}

func NewManager(cfg Config, params ManagerParams, logger *zap.Logger) (Manager, error) {
	if params.ObjectStore == nil {
		return nil, fmt.Errorf("object store is required")
	}
	if params.Uow == nil {
		return nil, fmt.Errorf("unit of work is required")
	}
	if params.Transactor == nil {
		return nil, fmt.Errorf("transactor is required")
	}
	if params.EncryptionService == nil {
		return nil, fmt.Errorf("encryption service is required")
	}
	return &manager{
		objectStore:       params.ObjectStore,
		uow:               params.Uow,
		transactor:        params.Transactor,
		encryptionService: params.EncryptionService,
		validator:         NewValidator(logger),
		logger:            logger.Named("crypto-material-manager"),
		cfg:               cfg,
	}, nil
}

// UploadFromMultipart wraps Upload and creates readers from provided [UploadFromMultipartPart.File] entries.
func (m *manager) UploadFromMultipart(ctx context.Context, params UploadFromMultipartParams) (MaterialInfo, error) {
	var cleanupFunctions []func()
	defer func() {
		for _, fn := range cleanupFunctions {
			fn()
		}
	}()

	uploadParams := UploadParams{
		UploadName: params.UploadName,
		ProjectID:  params.ProjectID,
		KeyID:      params.KeyID,
		Parts:      make([]UploadPart, 0, len(params.Parts)),
	}

	for _, part := range params.Parts {
		r, err := part.File.Open()
		if err != nil {
			return MaterialInfo{}, fmt.Errorf("failed to open multipart file: %w", err)
		}
		cleanupFunctions = append(cleanupFunctions, func() {
			if err := r.Close(); err != nil {
				m.logger.Error("failed to close multipart file", zap.Error(err))
			}
		})

		uploadParams.Parts = append(uploadParams.Parts, UploadPart{
			Name:      part.Name,
			Reader:    r,
			SizeBytes: part.SizeBytes,
			Metadata:  part.Metadata,
		})
	}
	return m.Upload(ctx, uploadParams)
}

// UploadFromBytes wraps Upload and creates readers from provided [UploadFromBytesPart.Data] entries.
func (m *manager) UploadFromBytes(ctx context.Context, params UploadFromBytesParams) (MaterialInfo, error) {
	uploadParams := UploadParams{
		UploadName: params.UploadName,
		ProjectID:  params.ProjectID,
		KeyID:      params.KeyID,
		Parts:      make([]UploadPart, 0, len(params.Parts)),
	}

	for _, part := range params.Parts {
		uploadParams.Parts = append(uploadParams.Parts, UploadPart{
			Name:      part.Name,
			Reader:    bytes.NewReader(part.Data),
			SizeBytes: part.SizeBytes,
			Metadata:  part.Metadata,
		})
	}
	return m.Upload(ctx, uploadParams)
}

// UploadFromPath wraps Upload and creates readers from provided [UploadFromPathPart.Source] entries.
func (m *manager) UploadFromPath(ctx context.Context, params UploadFromPathParams) (MaterialInfo, error) {
	var cleanupFunctions []func()
	defer func() {
		for _, fn := range cleanupFunctions {
			fn()
		}
	}()

	uploadParams := UploadParams{
		UploadName: params.UploadName,
		ProjectID:  params.ProjectID,
		KeyID:      params.KeyID,
		Parts:      make([]UploadPart, 0, len(params.Parts)),
	}

	for _, part := range params.Parts {
		file, err := os.Open(part.Source)
		if err != nil {
			return MaterialInfo{}, fmt.Errorf("failed to open file %s: %w", part.Source, err)
		}
		cleanupFunctions = append(cleanupFunctions, func() {
			if err := file.Close(); err != nil {
				m.logger.Error("failed to close file after upload", zap.Error(err))
			}
		})

		uploadParams.Parts = append(uploadParams.Parts, UploadPart{
			Name:      part.Name,
			Reader:    file,
			SizeBytes: part.SizeBytes,
			Metadata:  part.Metadata,
		})
	}
	return m.Upload(ctx, uploadParams)
}

// Upload manages the whole process of the crypto material upload. It can handle the upload of
// multiple files for different kinds of crypto material record. For example, [materialmodel.CryptoMaterialKindPublicCert] (1 cert file, unencrypted),
// [materialmodel.CryptoMaterialKindKeyPair] (1 cert file + 1 private key file, encrypted), [materialmodel.CryptoMaterialKindTrustBundle]
// (multiple cert files, unencrypted), etc.
//
// For multiple input files, the caller should provide a list of files with metadata in the [UploadParams.Parts].
// Each file will be saved as a temp file and validated by the [Validator].
//
// Upload cycle: temporary file(s) -> validation -> move file(s) to permanent location -> deterministic processing (db entries)
func (m *manager) Upload(ctx context.Context, params UploadParams) (MaterialInfo, error) {
	var cleanupFunctions []func()
	defer func() {
		for _, fn := range cleanupFunctions {
			fn()
		}
	}()

	m.logger.Debug("starting certificate upload", zap.String("upload_name", params.UploadName), zap.Int("to_upload_parts", len(params.Parts)))

	var validationParts []ValidationPart
	metadata := make(map[core.ObjectRef]string)

	for i, part := range params.Parts {
		if part.SizeBytes > m.cfg.MaxUploadSizeBytes {
			return MaterialInfo{}, core.NewSizeLimitExceededError(m.cfg.MaxUploadSizeBytes)
		}

		// save the part to a temp file and calculate its checksum
		tempData, err := os.CreateTemp("", "crypto-material-upload-*")
		if err != nil {
			return MaterialInfo{}, fmt.Errorf("failed to create temp file: %w", err)
		}
		tempPath := tempData.Name()
		cleanupFunctions = append(cleanupFunctions, func() {
			if err := tempData.Close(); err != nil {
				m.logger.Error("failed to close temp file", zap.Error(err))
			}
			if err := os.Remove(tempPath); err != nil {
				m.logger.Error("failed to remove temp file", zap.Error(err))
			}
		})

		hasher := sha256.New()
		copyLimit := m.cfg.MaxUploadSizeBytes
		if copyLimit < 1<<63-1 {
			copyLimit++
		}
		n, err := io.Copy(io.MultiWriter(tempData, hasher), io.LimitReader(part.Reader, copyLimit))
		if err != nil {
			m.logger.Error("failed to copy part to temp file", zap.Error(err))
			return MaterialInfo{}, fmt.Errorf("failed to copy part to temp file: %w", err)
		}
		if n > m.cfg.MaxUploadSizeBytes {
			return MaterialInfo{}, core.NewSizeLimitExceededError(m.cfg.MaxUploadSizeBytes)
		}
		checksumBytes := hasher.Sum(nil)
		checksumString := hex.EncodeToString(checksumBytes)
		if _, err := tempData.Seek(0, io.SeekStart); err != nil {
			return MaterialInfo{}, fmt.Errorf("failed to rewind temporary material: %w", err)
		}

		tempKey, err := core.BuildTempKey()
		if err != nil {
			return MaterialInfo{}, err
		}
		tempRef := core.ObjectRef{
			Bucket: core.BucketTemp,
			Key:    tempKey,
		}
		metadata[tempRef] = part.Name

		_, err = m.objectStore.Put(ctx, core.PutObjectData{
			Ref:               tempRef,
			SizeBytes:         n,
			ChecksumSHA256Hex: checksumString,
			R:                 tempData,
		})
		if err != nil {
			return MaterialInfo{}, fmt.Errorf("failed to put object to S3: %w", err)
		}

		// Re-open for reading
		data, info, err := m.objectStore.Get(ctx, tempRef)
		if err != nil {
			return MaterialInfo{}, fmt.Errorf("failed to get object from S3: %w", err)
		}
		if info.Checksum != "" && info.Checksum != checksumString {
			_ = data.Close()
			return MaterialInfo{}, fmt.Errorf("temporary material checksum changed: expected %s, got %s", checksumString, info.Checksum)
		}
		cleanupFunctions = append(cleanupFunctions, func() {
			if err := data.Close(); err != nil {
				m.logger.Error("failed to close object data",
					zap.String("bucket", info.Ref.Bucket.String()),
					zap.String("key", info.Ref.Key),
					zap.Error(err))
			}
		})

		partName := part.Name
		if partName == "" {
			partName = fmt.Sprintf("part-%d", i)
		}

		meta, err := json.Marshal(part.Metadata)
		if err != nil {
			m.logger.Error("failed to marshal metadata", zap.Error(err))
			return MaterialInfo{}, fmt.Errorf("failed to marshal metadata: %w", err)
		}
		validationParts = append(validationParts, ValidationPart{
			Name:     partName,
			Reader:   data,
			SizeHint: part.SizeBytes,
			ObjectRef: core.ObjectRef{
				Bucket: core.BucketTemp,
				Key:    tempKey,
			},
			Metadata: meta,
		})
	}

	validationRes, err := m.validator.Validate(ValidationInput{
		Parts: validationParts,
	})
	if err != nil {
		return MaterialInfo{}, err
	}
	m.logger.Debug("validation completed, proceeding to permanent save", zap.String("upload_name", params.UploadName), zap.String("upload_kind", validationRes.Kind.String()))

	switch validationRes.Kind {
	case materialmodel.CryptoMaterialKindPublicCert:
		return m.savePublicCertMaterial(ctx, validationRes, params)
	case materialmodel.CryptoMaterialKindKeyPair:
		return m.saveKeyPairMaterial(ctx, validationRes, params)
	case materialmodel.CryptoMaterialKindTrustBundle:
		return m.saveTrustBundleMaterial(ctx, validationRes, params)
	case materialmodel.CryptoMaterialKindCABundle:
		return m.saveCABundleMaterial(ctx, validationRes, params)
	default:
		return MaterialInfo{}, fmt.Errorf("unsupported certificate kind: %s", validationRes.Kind)
	}
}

func (m *manager) savePublicCertMaterial(
	ctx context.Context,
	result *ValidationResult,
	params UploadParams,
) (MaterialInfo, error) {
	// When validation result classified as public cert kind, we expect exactly ONE certificate in the result,
	// and we will create a single material with one entry for that cert.
	// Validator should ensure that these assumptions are met, so we will panic if not, since it indicates a bug in the validator.
	if len(result.Certs) != 1 {
		panic(fmt.Sprintf("expected exactly one cert in validation result for public cert kind, got %d", len(result.Certs)))
	}

	materialID, err := uuid.NewV7()
	if err != nil {
		return MaterialInfo{}, fmt.Errorf("failed to generate material ID: %w", err)
	}

	if params.KeyID != nil {
		return MaterialInfo{}, core.NewInvalidInputError("KeyID is not applicable for certificate materials")
	}

	var material *materialmodel.CryptoMaterial
	var entry *entrymodel.CryptoMaterialEntry
	var savedRef core.ObjectRef

	err = m.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		cert := result.Certs[0]

		material = &materialmodel.CryptoMaterial{
			ID:                 materialID,
			ProjectID:          params.ProjectID,
			KeyID:              params.KeyID,
			Kind:               materialmodel.CryptoMaterialKindPublicCert,
			Name:               cert.PartName,
			HasPrivateMaterial: false,
			Encrypted:          false,
		}

		entry, err = m.saveEntry(ctx, materialID, params, entrymodel.CryptoMaterialEntryTypeCertificate, 0, cert.ObjectRef, &cert, false)
		if err != nil {
			return err
		}

		key, err := core.BuildKey(core.BuildKeyParams{
			ProjectID: params.ProjectID,
			ObjectID:  entry.ID,
			Encrypted: false,
			Extension: ".crt",
		})
		if err != nil {
			return fmt.Errorf("failed to build object key: %w", err)
		}
		savedRef = core.ObjectRef{
			Bucket: core.BucketCryptoMaterials,
			Key:    key,
		}

		if err := txUow.CryptoMaterials().Create(ctx, material); err != nil {
			if errors.Is(err, database.ErrDuplicatedKey) {
				return core.NewDuplicateInputError("Crypto material with the same KID already exists for this project.")
			}
			return fmt.Errorf("failed to save crypto material: %w", err)
		}
		if err := txUow.CryptoEntries().Create(ctx, entry); err != nil {
			if errors.Is(err, database.ErrDuplicatedKey) {
				return core.NewDuplicateInputError("Crypto material entry already exists for this project.")
			}
			return fmt.Errorf("failed to save crypto material entry: %w", err)
		}

		return nil
	})

	if err != nil {
		if savedRef.Key != "" {
			_ = m.objectStore.Delete(ctx, savedRef)
		}
		return MaterialInfo{}, err
	}

	return MaterialInfo{
		ID:                 material.ID,
		Name:               material.Name,
		KeyID:              material.KeyID,
		ProjectID:          material.ProjectID,
		Encrypted:          material.Encrypted,
		HasPrivateMaterial: material.HasPrivateMaterial,
		Kind:               materialmodel.CryptoMaterialKindPublicCert,
		Entries:            1,
		StorageProvider:    m.objectStore.Kind(),
	}, nil
}

func (m *manager) saveKeyPairMaterial(ctx context.Context, result *ValidationResult, params UploadParams) (MaterialInfo, error) {
	materialID, err := uuid.NewV7()
	if err != nil {
		return MaterialInfo{}, fmt.Errorf("failed to generate material ID: %w", err)
	}

	if params.KeyID == nil {
		return MaterialInfo{}, core.NewInvalidInputError("KeyID is required for key pair materials")
	}

	var material *materialmodel.CryptoMaterial
	var entries []*entrymodel.CryptoMaterialEntry
	var savedRefs []core.ObjectRef

	err = m.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		material = &materialmodel.CryptoMaterial{
			ID:                 materialID,
			ProjectID:          params.ProjectID,
			KeyID:              params.KeyID,
			Kind:               materialmodel.CryptoMaterialKindKeyPair,
			Name:               params.UploadName,
			StorageProvider:    m.objectStore.Kind(),
			HasPrivateMaterial: true,
			Encrypted:          true,
		}

		// Always save the private key first (at position 0)
		pk := result.PrivateKeys[0]
		pkEntry, err := m.saveEntry(ctx, materialID, params, entrymodel.CryptoMaterialEntryTypePrivateKey, 0, pk.ObjectRef, &pk, true)
		if err != nil {
			return err
		}
		entries = append(entries, pkEntry)
		pkKey, err := core.BuildKey(core.BuildKeyParams{
			ObjectID:  pkEntry.ID,
			ProjectID: params.ProjectID,
			Encrypted: true,
			Extension: ".key",
		})
		if err != nil {
			return fmt.Errorf("failed to build object key: %w", err)
		}
		savedRefs = append(savedRefs, core.ObjectRef{
			Bucket: core.BucketCryptoMaterials,
			Key:    pkKey,
		})

		// Then save the matching cert or public key (at position 1)
		if len(result.CAPairs) == 1 {
			cert := result.CAPairs[0].Cert
			certEntry, err := m.saveEntry(ctx, materialID, params, entrymodel.CryptoMaterialEntryTypeCertificate, 1, cert.ObjectRef, &cert, true)
			if err != nil {
				return err
			}
			entries = append(entries, certEntry)
			key, err := core.BuildKey(core.BuildKeyParams{
				ObjectID:  certEntry.ID,
				ProjectID: params.ProjectID,
				Encrypted: true,
				Extension: ".crt",
			})
			if err != nil {
				return fmt.Errorf("failed to build object key: %w", err)
			}
			savedRefs = append(savedRefs, core.ObjectRef{
				Bucket: core.BucketCryptoMaterials,
				Key:    key,
			})
		} else if len(result.PublicKeys) == 1 {
			pub := result.PublicKeys[0]
			pubEntry, err := m.saveEntry(ctx, materialID, params, entrymodel.CryptoMaterialEntryTypePublicKey, 1, pub.ObjectRef, &pub, false)
			if err != nil {
				return err
			}
			entries = append(entries, pubEntry)
			key, err := core.BuildKey(core.BuildKeyParams{
				ObjectID:  pubEntry.ID,
				ProjectID: params.ProjectID,
				Encrypted: false,
				Extension: ".key",
			})
			if err != nil {
				return fmt.Errorf("failed to build object key: %w", err)
			}
			savedRefs = append(savedRefs, core.ObjectRef{
				Bucket: core.BucketCryptoMaterials,
				Key:    key,
			})
		}

		if err := txUow.CryptoMaterials().Create(ctx, material); err != nil {
			if errors.Is(err, database.ErrDuplicatedKey) {
				return core.NewDuplicateInputError("Crypto material with the same KID already exists for this project.")
			}
			return fmt.Errorf("failed to create material: %w", err)
		}
		if err := txUow.CryptoEntries().Create(ctx, entries...); err != nil {
			if errors.Is(err, database.ErrDuplicatedKey) {
				return core.NewDuplicateInputError("Crypto material entry already exists for this project.")
			}
			m.logger.Error("failed to save crypto material entries", zap.Error(err))
			return fmt.Errorf("failed to create entries: %w", err)
		}

		return nil
	})

	if err != nil {
		for _, ref := range savedRefs {
			_ = m.objectStore.Delete(ctx, ref)
		}
		return MaterialInfo{}, err
	}

	return MaterialInfo{
		ID:                 material.ID,
		Name:               material.Name,
		KeyID:              material.KeyID,
		Kind:               material.Kind,
		ProjectID:          material.ProjectID,
		Entries:            len(entries),
		HasPrivateMaterial: material.HasPrivateMaterial,
		Encrypted:          material.Encrypted,
		StorageProvider:    material.StorageProvider,
	}, nil
}

func (m *manager) saveTrustBundleMaterial(ctx context.Context, result *ValidationResult, params UploadParams) (MaterialInfo, error) {
	return m.saveBundleMaterial(ctx, result, params, materialmodel.CryptoMaterialKindTrustBundle)
}

func (m *manager) saveCABundleMaterial(ctx context.Context, result *ValidationResult, params UploadParams) (MaterialInfo, error) {
	return m.saveBundleMaterial(ctx, result, params, materialmodel.CryptoMaterialKindCABundle)
}

func (m *manager) saveBundleMaterial(ctx context.Context, result *ValidationResult, params UploadParams, kind materialmodel.CryptoMaterialKind) (MaterialInfo, error) {
	materialID, err := uuid.NewV7()
	if err != nil {
		return MaterialInfo{}, fmt.Errorf("failed to generate material ID: %w", err)
	}

	if params.KeyID != nil {
		return MaterialInfo{}, core.NewInvalidInputError("KeyID is not applicable for bundle materials")
	}

	var material *materialmodel.CryptoMaterial
	var entries []*entrymodel.CryptoMaterialEntry
	var savedRefs []core.ObjectRef

	err = m.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		material = &materialmodel.CryptoMaterial{
			ID:                 materialID,
			ProjectID:          params.ProjectID,
			Kind:               kind,
			Name:               params.UploadName,
			StorageProvider:    m.objectStore.Kind(),
			HasPrivateMaterial: false,
			Encrypted:          false,
		}

		for i, cert := range result.Certs {
			certEntry, err := m.saveEntry(ctx, materialID, params, entrymodel.CryptoMaterialEntryTypeCertificate, i, cert.ObjectRef, &cert, false)
			if err != nil {
				return err
			}
			entries = append(entries, certEntry)
			key, err := core.BuildKey(core.BuildKeyParams{
				ObjectID:  certEntry.ID,
				ProjectID: params.ProjectID,
				Encrypted: false,
				Extension: ".crt",
			})
			if err != nil {
				return fmt.Errorf("failed to build key: %w", err)
			}
			savedRefs = append(savedRefs, core.ObjectRef{
				Bucket: core.BucketCryptoMaterials,
				Key:    key,
			})
		}

		if err := txUow.CryptoMaterials().Create(ctx, material); err != nil {
			if errors.Is(err, database.ErrDuplicatedKey) {
				return core.NewDuplicateInputError("Crypto material with the same KID already exists for this project.")
			}
			return fmt.Errorf("failed to create material: %w", err)
		}

		if err := txUow.CryptoEntries().Create(ctx, entries...); err != nil {
			if errors.Is(err, database.ErrDuplicatedKey) {
				return core.NewDuplicateInputError("Crypto material entry already exists for this project.")
			}
			m.logger.Error("failed to save crypto material entries", zap.Error(err))
			return fmt.Errorf("failed to create entries: %w", err)
		}

		return nil
	})

	if err != nil {
		for _, ref := range savedRefs {
			_ = m.objectStore.Delete(ctx, ref)
		}
		return MaterialInfo{}, err
	}

	return MaterialInfo{
		ID:                 material.ID,
		Name:               material.Name,
		Kind:               material.Kind,
		ProjectID:          material.ProjectID,
		Entries:            len(entries),
		HasPrivateMaterial: material.HasPrivateMaterial,
		Encrypted:          material.Encrypted,
		StorageProvider:    material.StorageProvider,
	}, nil
}

func (m *manager) saveEntry(
	ctx context.Context,
	materialID uuid.UUID,
	params UploadParams,
	entryType entrymodel.CryptoMaterialEntryType,
	position int,
	tempRef core.ObjectRef,
	info any,
	encrypt bool,
) (*entrymodel.CryptoMaterialEntry, error) {
	entryID, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("failed to generate entry ID: %w", err)
	}

	data, tempInfo, err := m.objectStore.Get(ctx, tempRef)
	if err != nil {
		return nil, fmt.Errorf("failed to get object from S3: %w", err)
	}
	defer func() {
		if err := data.Close(); err != nil {
			m.logger.Error("failed to close object data",
				zap.String("bucket", tempRef.Bucket.String()),
				zap.String("key", tempRef.Key),
				zap.Error(err))
		}
	}()

	var ext string
	switch entryType {
	case entrymodel.CryptoMaterialEntryTypeCertificate:
		ext = ".crt"
	case entrymodel.CryptoMaterialEntryTypePrivateKey, entrymodel.CryptoMaterialEntryTypePublicKey:
		ext = ".key"
	}
	key, err := core.BuildKey(core.BuildKeyParams{
		ObjectType: core.ObjectCryptoMaterial,
		ProjectID:  params.ProjectID,
		ObjectID:   materialID,
		Encrypted:  encrypt,
		Extension:  ext,
	})
	ref := core.ObjectRef{
		Bucket: core.BucketCryptoMaterials,
		Key:    key,
	}
	var objectInfo core.ObjectInfo
	var envelope *encryption.Envelope
	var checksum string

	entry := &entrymodel.CryptoMaterialEntry{
		ID:              entryID,
		MaterialID:      materialID,
		EntryType:       entryType,
		Position:        position,
		StorageProvider: m.objectStore.Kind(),
		Key:             ref.Key,
		Checksum:        objectInfo.Checksum,
		SizeBytes:       objectInfo.SizeBytes,
	}

	switch v := info.(type) {
	case *CertInfo:
		entry.Sha256 = v.Sha256Hex
		entry.Algorithm = &v.PublicKey.Algorithm
		entry.Details = &v.PublicKey.Details
		entry.Subject = &v.Subject
		entry.Issuer = &v.Issuer
		entry.SerialHex = &v.SerialHex
		entry.NotBefore = &v.NotBefore
		entry.NotAfter = &v.NotAfter
		entry.IsCA = v.IsCA
		entry.Metadata = datatypes.JSON(v.Metadata)
		checksum = v.Sha256Hex
	case *PrivateKeyInfo:
		entry.Sha256 = v.PublicKey.Fingerprint
		entry.Algorithm = &v.Algorithm
		entry.Details = &v.Details
		entry.Metadata = datatypes.JSON(v.Metadata)
		checksum = v.PublicKey.Sha256Hex
	case *PublicKeyInfo:
		entry.Sha256 = v.Fingerprint
		entry.Algorithm = &v.Algorithm
		entry.Details = &v.Details
		entry.Metadata = datatypes.JSON(v.Metadata)
		checksum = v.Sha256Hex
	}

	if encrypt {
		if m.encryptionService == nil {
			return nil, fmt.Errorf("encryption service is required for private material")
		}
		env, err := m.encryptionService.EncryptReader(ctx, data)
		if err != nil {
			return nil, fmt.Errorf("failed to encrypt data: %w", err)
		}
		envelope = &env
		objectInfo, err = m.objectStore.Put(ctx, core.PutObjectData{
			SizeBytes:         int64(len(env.Ciphertext)),
			ChecksumSHA256Hex: sha256Hex(env.Ciphertext),
			Ref:               ref,
			R:                 bytes.NewReader(env.Ciphertext),
		})
		if err != nil {
			return nil, fmt.Errorf("failed to save encrypted object: %w", err)
		}
	} else {
		objectInfo, err = m.objectStore.Put(ctx, core.PutObjectData{
			SizeBytes:         tempInfo.SizeBytes,
			ChecksumSHA256Hex: checksum,
			Ref:               ref,
			R:                 data,
		})
		if err != nil {
			return nil, fmt.Errorf("failed to save object: %w", err)
		}
	}

	if envelope != nil {
		wrappedDEK := string(envelope.WrappedDEK)
		nonce := string(envelope.Nonce)
		entry.WrappedDEK = &wrappedDEK
		entry.EncryptionNonce = &nonce
		entry.EncryptionAlgorithm = &envelope.Algorithm
		entry.EncryptionProvider = &envelope.Provider

		if len(envelope.ProviderMetadata) > 0 {
			metaBytes, err := json.Marshal(envelope.ProviderMetadata)
			if err != nil {
				m.logger.Error("failed to serialize provider metadata", zap.Error(err))
				return nil, fmt.Errorf("failed to marshal provider metadata: %w", err)
			}
			entry.EncryptionProviderMetadata = metaBytes
		}
	}
	entry.Checksum = objectInfo.Checksum
	entry.SizeBytes = objectInfo.SizeBytes

	return entry, nil
}

func (m *manager) Delete(ctx context.Context, id uuid.UUID) error {
	return m.transactor.WithinTransaction(ctx, func(uow uow.UnitOfWork) error {
		material, err := uow.CryptoMaterials().Get(ctx, materialrepo.WithIDs(id))
		if err != nil {
			if errors.Is(err, database.ErrNotFound) {
				return core.NewObjectNotFoundError("crypto material not found")
			}
			m.logger.Error("failed to get crypto material", zap.Error(err))
			return fmt.Errorf("failed to get crypto material: %w", err)
		}

		entries, err := uow.CryptoEntries().UnpaginatedList(ctx, entryrepo.WithMaterialIDs(id))
		if err != nil {
			m.logger.Error("failed to list crypto material entries", zap.Error(err))
			return fmt.Errorf("failed to list crypto material entries: %w", err)
		}

		var refs []core.ObjectRef
		for _, entry := range entries {
			refs = append(refs, core.ObjectRef{
				Bucket: core.BucketCryptoMaterials,
				Key:    entry.Key,
			})
		}

		if _, err := uow.CryptoEntries().Delete(ctx, entryrepo.WithMaterialIDs(id)); err != nil {
			m.logger.Error("failed to delete crypto material entries", zap.Error(err))
			return fmt.Errorf("failed to delete crypto material entries: %w", err)
		}

		if _, err := uow.CryptoMaterials().Delete(ctx, materialrepo.WithIDs(material.ID)); err != nil {
			m.logger.Error("failed to delete crypto material", zap.Error(err))
			return fmt.Errorf("failed to delete crypto material: %w", err)
		}

		for _, ref := range refs {
			if err := m.objectStore.Delete(ctx, ref); err != nil {
				m.logger.Error("failed to delete object from object store", zap.Error(err), zap.Any("object_ref", ref))
				return fmt.Errorf("failed to delete object from object store: %w", err)
			}
		}

		return nil
	})
}
