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

package material

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	projectrepo "github.com/mikhail5545/wasmforge/internal/database/project"
	materialrepo "github.com/mikhail5545/wasmforge/internal/database/storage/crypto/material"
	"github.com/mikhail5545/wasmforge/internal/database/uow"
	inerrors "github.com/mikhail5545/wasmforge/internal/errors"
	projectmodel "github.com/mikhail5545/wasmforge/internal/models/project"
	materialmodel "github.com/mikhail5545/wasmforge/internal/models/storage/crypto/material"
	"github.com/mikhail5545/wasmforge/internal/storage/materials"
	"go.uber.org/zap"
)

type Service struct {
	uow     uow.UnitOfWork
	manager materials.Manager
	logger  *zap.Logger
}

func New(uow uow.UnitOfWork, manager materials.Manager, logger *zap.Logger) (*Service, error) {
	if uow == nil {
		return nil, fmt.Errorf("unit of work is required")
	}
	if manager == nil {
		return nil, fmt.Errorf("manager is required")
	}
	if logger == nil {
		return nil, fmt.Errorf("logger is required")
	}
	return &Service{
		uow:     uow,
		manager: manager,
		logger:  logger.Named("crypto-material-service"),
	}, nil
}

func (s *Service) Get(ctx context.Context, cmd GetCommand) (*materialmodel.CryptoMaterial, error) {
	if err := cmd.Validate(); err != nil {
		return nil, inerrors.NewValidationError("", err)
	}

	projectIdOpt, err := resolveProjectIdentifier(cmd.ProjectID, cmd.ProjectSlug)
	if err != nil {
		return nil, err
	}
	material, err := s.uow.CryptoMaterials().Get(ctx, materialrepo.WithIDs(cmd.ID), projectIdOpt, materialrepo.WithPreloads(materialrepo.PreloadEntries))
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, inerrors.NewNotFoundError("Crypto material not found.")
		}
		s.logger.Error("failed to get crypto material", zap.String("id", cmd.ID.String()), zap.Error(err))
		return nil, fmt.Errorf("failed to get crypto material: %w", err)
	}
	return material, nil
}

func (s *Service) List(ctx context.Context, cmd ListCommand) ([]*materialmodel.CryptoMaterial, string, error) {
	if err := cmd.Validate(); err != nil {
		return nil, "", inerrors.NewValidationError("", err)
	}

	projectIdOpt, err := resolveProjectIdentifier(cmd.ProjectID, cmd.ProjectSlug)
	if err != nil {
		return nil, "", err
	}
	opt := []materialrepo.FilterOption{
		materialrepo.WithIDs(cmd.IDs...),
		projectIdOpt,
		materialrepo.WithKeyIDs(cmd.KeyIDs...),
		materialrepo.WithKinds(cmd.Kinds...),
		materialrepo.WithOrder(cmd.OrderField, cmd.OrderDirection),
		materialrepo.WithPagination(cmd.PageSize, cmd.PageToken),
	}
	if cmd.Encrypted != nil {
		opt = append(opt, materialrepo.WithEncrypted(*cmd.Encrypted))
	}
	if cmd.HasPrivateMaterial != nil {
		opt = append(opt, materialrepo.WithHasPrivateMaterial(*cmd.HasPrivateMaterial))
	}
	if cmd.Search != nil {
		opt = append(opt, materialrepo.WithSearch(*cmd.Search))
	}

	list, token, err := s.uow.CryptoMaterials().List(ctx, opt...)
	if err != nil {
		s.logger.Error("failed to list crypto materials", zap.Error(err))
		return nil, "", fmt.Errorf("failed to list crypto materials: %w", err)
	}
	return list, token, nil
}

func (s *Service) Upload(ctx context.Context, cmd UploadCommand) (*materialmodel.CryptoMaterial, error) {
	if err := cmd.Validate(); err != nil {
		return nil, inerrors.NewValidationError("", err)
	}

	project, err := s.getProject(ctx, cmd.ProjectID)
	if err != nil {
		return nil, err
	}
	if project.Status == projectmodel.StatusArchived {
		return nil, inerrors.NewConflictError("Cannot upload crypto material; the project is archived.")
	}

	params := materials.UploadFromMultipartParams{
		UploadName: cmd.Name,
		ProjectID:  project.ID,
		KeyID:      cmd.KeyID,
		Parts:      make([]materials.UploadFromMultipartPart, 0, len(cmd.Files)),
	}
	for _, file := range cmd.Files {
		params.Parts = append(params.Parts, materials.UploadFromMultipartPart{
			Name:      file.Filename,
			SizeBytes: file.Size,
			File:      file,
		})
	}

	result, err := s.manager.UploadFromMultipart(ctx, params)
	if err != nil {
		return nil, err
	}

	created, err := s.uow.CryptoMaterials().Get(ctx, materialrepo.WithIDs(result.ID), materialrepo.WithPreloads(materialrepo.PreloadEntries))
	if err != nil {
		s.logger.Error("failed to fetch created crypto material", zap.String("supposed_id", result.ID.String()), zap.Error(err))
		return nil, fmt.Errorf("failed to fetch created crypto material: %w", err)
	}
	return created, nil
}

func (s *Service) Delete(ctx context.Context, cmd DeleteCommand) error {
	if err := cmd.Validate(); err != nil {
		return inerrors.NewValidationError("", err)
	}

	project, err := s.getProject(ctx, cmd.ProjectID)
	if err != nil {
		return err
	}
	if project.Status == projectmodel.StatusArchived {
		return inerrors.NewConflictError("Cannot delete crypto material; the project is archived.")
	}

	material, err := s.uow.CryptoMaterials().Get(ctx, materialrepo.WithIDs(cmd.ID))
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return inerrors.NewNotFoundError("Crypto material not found.")
		}
		s.logger.Error("failed to get crypto material", zap.String("id", cmd.ID.String()), zap.Error(err))
		return fmt.Errorf("failed to get crypto material: %w", err)
	}
	if project.ID != material.ProjectID {
		return inerrors.NewConflictError("Crypto material does not belong to the specified project.")
	}

	config, err := s.uow.Config().Get(ctx)
	if err != nil {
		s.logger.Error("failed to get proxy server config", zap.Error(err))
		return fmt.Errorf("failed to get proxy server config: %w", err)
	}
	if config.TLSMaterialID != nil && *config.TLSMaterialID == cmd.ID {
		return inerrors.NewConflictError("Material is currently being used for the proxy server TLS configuration and cannot be deleted.")
	}

	if material.KeyID != nil {
		issuanceConfigCount, err := s.uow.AuthConfig().AuthIssuanceReferencingCryptoMaterialCount(ctx, *material.KeyID)
		if err != nil {
			s.logger.Error("failed to count auth issuance configs referencing crypto material", zap.String("key_id", *material.KeyID), zap.Error(err))
			return fmt.Errorf("failed to count auth issuance configs referencing crypto material: %w", err)
		}
		if issuanceConfigCount > 0 {
			return inerrors.NewConflictError("Material is currently being used by one or more auth issuance configurations and cannot be deleted.")
		}
	}
	return s.manager.Delete(ctx, cmd.ID)
}

func (s *Service) getProject(ctx context.Context, projectID uuid.UUID) (*projectmodel.Project, error) {
	project, err := s.uow.Projects().Get(ctx, projectrepo.WithIDs(projectID))
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, inerrors.NewNotFoundError("Project not found.")
		}
		s.logger.Error("failed to get project", zap.String("project_id", projectID.String()), zap.Error(err))
		return nil, fmt.Errorf("failed to get project: %w", err)
	}
	return project, nil
}
