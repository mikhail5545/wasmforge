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

package config

import (
	"context"
	"errors"
	"fmt"
	"reflect"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	materialrepo "github.com/mikhail5545/wasmforge/internal/database/storage/crypto/material"
	"github.com/mikhail5545/wasmforge/internal/database/uow"
	inerrors "github.com/mikhail5545/wasmforge/internal/errors"
	configmodel "github.com/mikhail5545/wasmforge/internal/models/proxy/config"
	entrymodel "github.com/mikhail5545/wasmforge/internal/models/storage/crypto/entry"
	materialmodel "github.com/mikhail5545/wasmforge/internal/models/storage/crypto/material"
	"github.com/mikhail5545/wasmforge/internal/proxy/server"
	"go.uber.org/zap"
)

type Service struct {
	server     *server.Server
	uow        uow.UnitOfWork
	transactor uow.Transactor
	logger     *zap.Logger
}

type ServiceParams struct {
	Uow        uow.UnitOfWork
	Transactor uow.Transactor
}

func (s *Service) SetServer(srv *server.Server) {
	s.server = srv
}

func New(params ServiceParams, logger *zap.Logger) (*Service, error) {
	if params.Uow == nil {
		return nil, fmt.Errorf("unit of work is required")
	}
	if params.Transactor == nil {
		return nil, fmt.Errorf("transactor is required")
	}
	if logger == nil {
		return nil, fmt.Errorf("logger is required")
	}
	return &Service{
		uow:        params.Uow,
		transactor: params.Transactor,
		logger:     logger.Named("proxy-config-service"),
	}, nil
}

func (s *Service) Init(ctx context.Context) error {
	_, err := s.uow.Config().Get(ctx)
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		s.logger.Error("failed to get proxy config during initialization", zap.Error(err))
		return fmt.Errorf("failed to get proxy config during initialization: %w", err)
	}
	if err == nil {
		s.logger.Info("proxy config already exists, skipping initialization")
		return nil
	}

	config := configmodel.NewDefault()
	if err := s.uow.Config().Create(ctx, config); err != nil {

		s.logger.Error("failed to initialize proxy config", zap.Error(err))
		return fmt.Errorf("failed to initialize proxy config")
	}
	return nil
}

// Get returns the current proxy configuration along with a boolean indicating whether the server is currently running.
func (s *Service) Get(ctx context.Context) (*configmodel.Config, bool, error) {
	config, err := s.uow.Config().Get(ctx)
	if err != nil {
		s.logger.Error("failed to get proxy config", zap.Error(err))
		return nil, false, fmt.Errorf("failed to get proxy config")
	}
	return config, s.server.HTTPServerInstance() != nil, nil
}

func (s *Service) Update(ctx context.Context, cmd UpdateCommand) error {
	if err := cmd.Validate(); err != nil {
		return inerrors.NewValidationError("", err)
	}
	if s.server.HTTPServerInstance() != nil {
		return inerrors.NewConflictError("Cannot update proxy config while server is running, please stop the server first.")
	}

	return s.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		config, err := txUow.Config().Get(ctx)
		if err != nil {
			s.logger.Error("failed to get proxy config for update", zap.Error(err))
			return fmt.Errorf("failed to get proxy config for update: %w", err)
		}

		candidate, fields, err := applyUpdates(config, cmd)
		if err != nil {
			return inerrors.NewValidationError("Failed to apply updates.", err)
		}
		if err := candidate.Validate(); err != nil {
			return inerrors.NewValidationError("Invalid config data.", err)
		}

		if candidate.TLSMaterialID != config.TLSMaterialID {
			if err := s.checkTLSMaterial(ctx, txUow, candidate.TLSMaterialID); err != nil {
				return err
			}
		}

		if err := txUow.Config().Update(ctx, fields, candidate); err != nil {
			s.logger.Error("failed to update proxy server config", zap.Error(err))
			return fmt.Errorf("failed to update proxy server config: %w", err)
		}

		return nil
	})
}

func applyUpdates(config *configmodel.Config, cmd UpdateCommand) (*configmodel.Config, []string, error) {
	candidate := *config

	if cmd.ListenPort.Set {
		if cmd.ListenPort.Value == nil {
			return nil, nil, fmt.Errorf("listenPort cannot be nil")
		}
		candidate.ListenPort = *cmd.ListenPort.Value
	}
	if cmd.ReadHeaderTimeout.Set {
		if cmd.ReadHeaderTimeout.Value == nil {
			return nil, nil, fmt.Errorf("readHeaderTimeout cannot be nil")
		}
		candidate.ReadHeaderTimeout = *cmd.ReadHeaderTimeout.Value
	}
	if cmd.TLSMaterialID.Set {
		if cmd.TLSEnabled.Value != nil && cmd.TLSMaterialID.Value == nil {
			return nil, nil, fmt.Errorf("tlsMaterialID cannot be nil with enabled tls")
		}
		candidate.TLSMaterialID = cmd.TLSMaterialID.Value
	}
	if cmd.TLSEnabled.Set {
		if cmd.TLSEnabled.Value == nil {
			return nil, nil, fmt.Errorf("tlsEnabled cannot be nil")
		}
		candidate.TLSEnabled = *cmd.TLSEnabled.Value
	}
	return &candidate, diffConfig(config, &candidate), nil
}

func diffConfig(before, after *configmodel.Config) []string {
	var fields []string
	if before.ReadHeaderTimeout != after.ReadHeaderTimeout {
		fields = append(fields, "read_header_timeout")
	}
	if before.ListenPort != after.ListenPort {
		fields = append(fields, "listen_port")
	}
	if before.TLSEnabled != after.TLSEnabled {
		fields = append(fields, "tls_enabled")
	}
	if !reflect.DeepEqual(before.TLSMaterialID, after.TLSMaterialID) {
		fields = append(fields, "tls_material_id")
	}
	return fields
}

func (s *Service) checkTLSMaterial(ctx context.Context, txUow uow.UnitOfWork, materialID *uuid.UUID) error {
	if materialID == nil {
		return nil
	}

	material, err := txUow.CryptoMaterials().Get(ctx, materialrepo.WithIDs(*materialID), materialrepo.WithPreloads(materialrepo.PreloadEntries))
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return inerrors.NewNotFoundError("Crypto material does not exist.")
		}
		s.logger.Error("failed to get crypto material", zap.String("material_id", materialID.String()), zap.Error(err))
		return fmt.Errorf("failed to get crypto material: %w", err)
	}
	if material.Kind != materialmodel.CryptoMaterialKindKeyPair {
		return inerrors.NewInvalidArgumentError("Crypto material is not a key pair.")
	}
	if len(material.Entries) == 0 {
		return inerrors.NewInvalidArgumentError("Crypto material has no valid entries.")
	}

	var certFound, privateKeyFound bool
	for _, entry := range material.Entries {
		switch entry.EntryType {
		case entrymodel.CryptoMaterialEntryTypeCertificate:
			if certFound {
				return inerrors.NewConflictError("Crypto material contains multiple certificates.")
			}
			certFound = true
		case entrymodel.CryptoMaterialEntryTypePrivateKey:
			if privateKeyFound {
				return inerrors.NewConflictError("Crypto material contains multiple private keys.")
			}
			privateKeyFound = true
		case entrymodel.CryptoMaterialEntryTypePublicKey:
			return inerrors.NewConflictError("Crypto material contains public key.")
		}
	}

	if !certFound && !privateKeyFound {
		return inerrors.NewConflictError("Crypto material is a key pair but no certificate and private key were found.")
	}

	return nil
}
