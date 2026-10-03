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

package artifacts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	objectrepo "github.com/mikhail5545/wasmforge/internal/database/storage/object"
	"github.com/mikhail5545/wasmforge/internal/database/uow"
	objectmodel "github.com/mikhail5545/wasmforge/internal/models/storage/object"
	"github.com/mikhail5545/wasmforge/internal/storage/core"
	"go.uber.org/zap"
)

type (
	UploadParams struct {
		UploadName string

		ProjectID uuid.UUID
		R         io.Reader
		SizeBytes int64
	}

	UploadFromPathParams struct {
		UploadName string

		ProjectID uuid.UUID
		Path      string
		SizeBytes int64
	}

	UploadFromMultipartParams struct {
		UploadName string

		ProjectID uuid.UUID
		File      *multipart.FileHeader
		SizeBytes int64
	}

	UploadFromBytesParams struct {
		UploadName string

		ProjectID uuid.UUID
		Data      []byte
		SizeBytes int64
	}

	ObjectInfo struct {
		ID              uuid.UUID
		Name            string
		ProjectID       uuid.UUID
		Status          objectmodel.Status
		SizeBytes       int64
		Sha256          string
		Metadata        Metadata
		StorageProvider core.Provider
	}

	Config struct {
		MaxUploadSizeBytes int64
	}

	ManagerParams struct {
		Uow         uow.UnitOfWork
		Transactor  uow.Transactor
		ObjectStore core.ObjectStore
	}
)

type Manager interface {
	UploadFromMultipart(ctx context.Context, params UploadFromMultipartParams) (ObjectInfo, error)
	UploadFromPath(ctx context.Context, params UploadFromPathParams) (ObjectInfo, error)
	UploadFromBytes(ctx context.Context, params UploadFromBytesParams) (ObjectInfo, error)
	Upload(ctx context.Context, params UploadParams) (ObjectInfo, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type manager struct {
	cfg         Config
	validator   *Validator
	uow         uow.UnitOfWork
	transactor  uow.Transactor
	objectStore core.ObjectStore
	logger      *zap.Logger
}

func NewManager(cfg Config, params ManagerParams, compiler ModuleCompiler, logger *zap.Logger) Manager {
	return &manager{
		cfg:         cfg,
		validator:   NewValidator(compiler, logger),
		uow:         params.Uow,
		transactor:  params.Transactor,
		objectStore: params.ObjectStore,
		logger:      logger.Named("storage-artefacts-manager"),
	}
}

func (m *manager) UploadFromMultipart(ctx context.Context, params UploadFromMultipartParams) (ObjectInfo, error) {
	m.logger.Debug("uploading artifact from multipart file header", zap.String("name", params.UploadName))

	r, err := params.File.Open()
	if err != nil {
		m.logger.Error("failed to open multipart file", zap.Error(err))
		return ObjectInfo{}, fmt.Errorf("failed to open multipart file: %w", err)
	}
	defer func() {
		if err := r.Close(); err != nil {
			m.logger.Error("failed to close multipart file", zap.Error(err))
		}
	}()

	return m.Upload(ctx, UploadParams{
		UploadName: params.UploadName,
		ProjectID:  params.ProjectID,
		R:          r,
		SizeBytes:  params.SizeBytes,
	})
}

func (m *manager) UploadFromPath(ctx context.Context, params UploadFromPathParams) (ObjectInfo, error) {
	m.logger.Debug("uploading artifact from path header", zap.String("name", params.UploadName))

	file, err := os.Open(params.Path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			m.logger.Error("provided source file does not exist", zap.String("name", params.UploadName), zap.String("path", params.Path), zap.Error(err))
			return ObjectInfo{}, fmt.Errorf("provided source file does not exist: %w", err)
		}
		m.logger.Error("failed to open source file", zap.Error(err))
		return ObjectInfo{}, fmt.Errorf("failed to open source file: %w", err)
	}
	defer func() {
		if err := file.Close(); err != nil {
			m.logger.Error("failed to close source file", zap.Error(err))
		}
	}()

	return m.Upload(ctx, UploadParams{
		UploadName: params.UploadName,
		ProjectID:  params.ProjectID,
		R:          file,
	})
}

func (m *manager) UploadFromBytes(ctx context.Context, params UploadFromBytesParams) (ObjectInfo, error) {
	m.logger.Debug("uploading artifact from bytes header", zap.String("name", params.UploadName))

	return m.Upload(ctx, UploadParams{
		UploadName: params.UploadName,
		ProjectID:  params.ProjectID,
		R:          bytes.NewReader(params.Data),
	})
}

func (m *manager) Upload(ctx context.Context, params UploadParams) (ObjectInfo, error) {
	m.logger.Debug("uploading artifact", zap.String("name", params.UploadName))

	if params.SizeBytes > m.cfg.MaxUploadSizeBytes {
		return ObjectInfo{}, core.NewSizeLimitExceededError(fmt.Sprintf("file size %d exceeds the maximum allowed size of %d bytes", params.SizeBytes, m.cfg.MaxUploadSizeBytes))
	}

	tempKey, err := core.BuildTempKey()
	if err != nil {
		return ObjectInfo{}, err
	}
	defer func() {
		if err := os.Remove(tempKey); err != nil && !errors.Is(err, os.ErrNotExist) {
			m.logger.Warn("failed to remove temporary artifact", zap.String("key", tempKey), zap.Error(err))
		}
	}()
	if err := os.MkdirAll(filepath.Dir(tempKey), 0755); err != nil {
		return ObjectInfo{}, fmt.Errorf("create temporary artifact directory: %w", err)
	}

	dest, err := os.Create(tempKey)
	if err != nil {
		m.logger.Error("failed to create temp file", zap.Error(err))
		return ObjectInfo{}, fmt.Errorf("failed to create temp file: %w", err)
	}
	defer func() {
		if err := dest.Close(); err != nil {
			m.logger.Error("failed to close temp file", zap.Error(err))
		}
	}()

	written, err := io.Copy(dest, io.LimitReader(params.R, m.cfg.MaxUploadSizeBytes+1))
	if err != nil {
		if err := dest.Close(); err != nil {
			m.logger.Error("failed to close temp file", zap.Error(err))
		}
		return ObjectInfo{}, fmt.Errorf("failed to write to temp file: %w", err)
	}
	if written > m.cfg.MaxUploadSizeBytes {
		return ObjectInfo{}, core.NewSizeLimitExceededError(fmt.Sprintf("file exceeds maximum size of %d bytes", m.cfg.MaxUploadSizeBytes))
	}
	m.logger.Debug("saved file to temporary storage", zap.String("key", tempKey))
	if err := dest.Close(); err != nil {
		m.logger.Error("failed to close temp file", zap.Error(err))
		return ObjectInfo{}, fmt.Errorf("failed to close temp file: %w", err)
	}

	// Reopen for reading
	readDest, err := os.Open(tempKey)
	if err != nil {
		m.logger.Error("failed to open temp file", zap.Error(err))
		return ObjectInfo{}, fmt.Errorf("failed to open temp file: %w", err)
	}
	defer func() {
		if err := readDest.Close(); err != nil {
			m.logger.Error("failed to close temp file", zap.Error(err))
		}
	}()

	validationInput := ValidationInput{
		Name:     params.UploadName,
		R:        readDest,
		SizeHint: params.SizeBytes,
	}
	validationRes, err := m.validator.Validate(ctx, validationInput)
	if err != nil {
		m.logger.Error("validation returned an error", zap.Error(err))
		return ObjectInfo{}, err
	}

	m.logger.Debug("validation successful, proceeding to moving file to final location")

	return m.saveArtifact(ctx, validationRes, params, tempKey)
}

func (m *manager) saveArtifact(ctx context.Context, validationRes ValidationResult, params UploadParams, tempKey string) (ObjectInfo, error) {
	artifactID, err := uuid.NewV7()
	if err != nil {
		m.logger.Error("failed to generate artifact ID", zap.Error(err))
		return ObjectInfo{}, fmt.Errorf("failed to generate artifact ID: %w", err)
	}

	metadata, err := json.Marshal(validationRes.Metadata)
	if err != nil {
		m.logger.Error("failed to marshal artifact metadata", zap.Error(err))
		return ObjectInfo{}, fmt.Errorf("failed to marshal artifact metadata: %w", err)
	}

	savedKey, err := core.BuildKey(core.BuildKeyParams{
		ObjectType: core.ObjectArtifact,
		ObjectID:   artifactID,
		ProjectID:  params.ProjectID,
	})
	savedRef := core.ObjectRef{
		Bucket: core.BucketArtifacts,
		Key:    savedKey,
	}

	// Reopen for reading
	file, err := os.Open(tempKey)
	if err != nil {
		m.logger.Error("failed to open temp file", zap.Error(err))
		return ObjectInfo{}, fmt.Errorf("failed to open temp file: %w", err)
	}
	defer func() {
		if err := file.Close(); err != nil {
			m.logger.Error("failed to close temp file", zap.Error(err))
		}
	}()

	info, err := m.objectStore.Put(ctx, core.PutObjectData{
		ChecksumSHA256Hex: validationRes.ChecksumSHA256Hex,
		SizeBytes:         params.SizeBytes,
		Ref:               savedRef,
		R:                 file,
	})
	if err != nil {
		m.logger.Error("failed to save artifact", zap.Error(err))
		return ObjectInfo{}, fmt.Errorf("failed to save artifact: %w", err)
	}

	object := &objectmodel.ArtifactObject{
		ID:              artifactID,
		ProjectID:       params.ProjectID,
		Key:             savedRef.Key,
		Name:            params.UploadName,
		Sha256:          validationRes.ChecksumSHA256Hex,
		SizeBytes:       info.SizeBytes,
		Status:          objectmodel.StatusValidated,
		StorageProvider: m.objectStore.Kind(),
		Metadata:        metadata,
	}

	m.logger.Debug("saving artifact info to the database", zap.String("name", params.UploadName))
	err = m.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		if err := txUow.Objects().Create(ctx, object); err != nil {
			if errors.Is(err, database.ErrDuplicatedKey) {
				return core.NewDuplicateInputError("same file with the same checksum already exists")
			}
			m.logger.Error("failed to create artifact object", zap.Error(err))
			return fmt.Errorf("failed to create artifact object: %w", err)
		}
		return nil
	})
	if err != nil {
		// Delete file in case of any error to avoid orphaned files
		if savedRef.Key != "" {
			_ = m.objectStore.Delete(ctx, savedRef)
		}
		return ObjectInfo{}, err
	}
	return ObjectInfo{
		ID:              artifactID,
		Name:            object.Name,
		ProjectID:       object.ProjectID,
		Status:          object.Status,
		SizeBytes:       object.SizeBytes,
		Sha256:          object.Sha256,
		Metadata:        validationRes.Metadata,
		StorageProvider: object.StorageProvider,
	}, nil
}

func (m *manager) Delete(ctx context.Context, id uuid.UUID) error {
	return m.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		object, err := txUow.Objects().Get(ctx, objectrepo.WithIDs(id))
		if err != nil {
			if errors.Is(err, database.ErrNotFound) {
				return core.NewObjectNotFoundError("Artifact not found.")
			}
			m.logger.Error("failed to get artifact object for deletion", zap.Error(err))
			return fmt.Errorf("failed to get artifact object for deletion: %w", err)
		}

		ref := core.ObjectRef{
			Bucket: core.BucketArtifacts,
			Key:    object.Key,
		}

		if err := txUow.Objects().Delete(ctx, objectrepo.WithIDs(id)); err != nil {
			m.logger.Error("failed to delete artifact object from database", zap.Error(err))
			return fmt.Errorf("failed to delete artifact object from database: %w", err)
		}

		if err := m.objectStore.Delete(ctx, ref); err != nil {
			m.logger.Error("failed to delete artifact object from storage", zap.Error(err))
			return fmt.Errorf("failed to delete artifact object from storage: %w", err)
		}

		return nil
	})
}
