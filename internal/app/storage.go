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

package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mikhail5545/wasmforge/internal/storage/artifacts"
	"github.com/mikhail5545/wasmforge/internal/storage/core"
	"github.com/mikhail5545/wasmforge/internal/storage/fs"
	"github.com/mikhail5545/wasmforge/internal/storage/materials"
	"github.com/mikhail5545/wasmforge/internal/storage/s3"
	"go.uber.org/zap"
)

type storageComponents struct {
	objectStore      core.ObjectStore
	artifactProvider artifacts.Provider
	artifactManager  artifacts.Manager
	materialProvider materials.Provider
	materialManager  materials.Manager
}

func (a *App) setupStorage(ctx context.Context, cfg Config) (storageComponents, error) {
	store, err := a.setupObjectStore(ctx, cfg)
	if err != nil {
		a.logger.Error("failed to initialize object store", zap.Error(err))
		return storageComponents{}, fmt.Errorf("failed to initialize object store: %w", err)
	}
	components := storageComponents{
		objectStore: store,
	}

	components.materialProvider, err = materials.NewProvider(materials.ProviderParams{
		Uow:               a.database.uow,
		Transactor:        a.database.transactor,
		ObjectStore:       store,
		EncryptionService: a.encryption,
	}, a.logger)
	if err != nil {
		a.logger.Error("failed to initialize material provider", zap.Error(err))
		return storageComponents{}, fmt.Errorf("failed to initialize material provider: %w", err)
	}

	components.materialManager, err = materials.NewManager(materials.Config{
		MaxUploadSizeBytes: cfg.StorageConfig.MaxCryptoMaterialSizeBytes,
	}, materials.ManagerParams{
		Uow:               a.database.uow,
		Transactor:        a.database.transactor,
		ObjectStore:       store,
		EncryptionService: a.encryption,
	}, a.logger)
	if err != nil {
		a.logger.Error("failed to initialize material manager", zap.Error(err))
		return storageComponents{}, fmt.Errorf("initialize material manager: %w", err)
	}

	components.artifactProvider, err = artifacts.NewProvider(artifacts.ProviderParams{
		Uow:         a.database.uow,
		Transactor:  a.database.transactor,
		ObjectStore: store,
	}, a.logger)
	if err != nil {
		a.logger.Error("failed to initialize artifact provider", zap.Error(err))
		return storageComponents{}, fmt.Errorf("initialize artifact provider: %w", err)
	}

	components.artifactManager, err = artifacts.NewManager(artifacts.Config{
		MaxUploadSizeBytes: cfg.StorageConfig.MaxArtifactSizeBytes,
	}, artifacts.ManagerParams{
		Uow:         a.database.uow,
		Transactor:  a.database.transactor,
		ObjectStore: store,
	}, a.logger)
	if err != nil {
		a.logger.Error("failed to initialize artifact manager", zap.Error(err))
		return storageComponents{}, fmt.Errorf("initialize artifact manager: %w", err)
	}

	return components, nil
}

func (a *App) setupObjectStore(ctx context.Context, cfg Config) (store core.ObjectStore, err error) {
	switch cfg.StorageConfig.Provider {
	case "", StorageProviderLocalFS:
		root := cfg.LocalConfig.DataRoot
		if strings.TrimSpace(root) == "" {
			root = defaultStorageDir
		}
		path, err := filepath.Abs(root)
		if err != nil {
			return nil, fmt.Errorf("failed to get absolute path for storage dir: %w", err)
		}
		if err := os.MkdirAll(path, 0755); err != nil {
			return nil, fmt.Errorf("failed to create storage dir: %w", err)
		}
		store = fs.New(fs.Config{
			DataRoot:              path,
			MaxSizeBytes:          cfg.StorageConfig.MaxSizeBytes,
			TempBucket:            cfg.StorageConfig.TempBucket,
			ArtifactsBucket:       cfg.StorageConfig.ArtifactsBucket,
			CryptoMaterialsBucket: cfg.StorageConfig.CryptoMaterialsBucket,
		}, a.logger)
	case core.ProviderS3.String():
		store, err = s3.New(ctx, s3.Config{
			AccessKey:             cfg.S3Config.AccessKey,
			SecretKey:             cfg.S3Config.SecretKey,
			Region:                cfg.S3Config.Region,
			Endpoint:              cfg.S3Config.Endpoint,
			MaxSizeBytes:          cfg.StorageConfig.MaxSizeBytes,
			TempBucket:            cfg.StorageConfig.TempBucket,
			ArtifactsBucket:       cfg.StorageConfig.ArtifactsBucket,
			CryptoMaterialsBucket: cfg.StorageConfig.CryptoMaterialsBucket,
		}, a.logger)
	default:
		err = fmt.Errorf("unsupported storage provider: %s", cfg.StorageConfig.Provider)
	}
	return store, err
}
