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

package object

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	versionrepo "github.com/mikhail5545/wasmforge/internal/database/app/version"
	projectrepo "github.com/mikhail5545/wasmforge/internal/database/project"
	objectrepo "github.com/mikhail5545/wasmforge/internal/database/storage/object"
	"github.com/mikhail5545/wasmforge/internal/database/uow"
	serviceerrors "github.com/mikhail5545/wasmforge/internal/errors"
	projectmodel "github.com/mikhail5545/wasmforge/internal/models/project"
	objectmodel "github.com/mikhail5545/wasmforge/internal/models/storage/object"
	"github.com/mikhail5545/wasmforge/internal/storage/artifacts"
	"github.com/mikhail5545/wasmforge/internal/storage/core"
	"go.uber.org/zap"
)

type Service struct {
	manager    artifacts.Manager
	uow        uow.UnitOfWork
	transactor uow.Transactor
	logger     *zap.Logger
}

type ServiceParams struct {
	Manager    artifacts.Manager
	Uow        uow.UnitOfWork
	Transactor uow.Transactor
}

func New(params ServiceParams, logger *zap.Logger) (*Service, error) {
	if params.Manager == nil {
		return nil, fmt.Errorf("manager is required")
	}
	if params.Uow == nil {
		return nil, fmt.Errorf("unit of work is required")
	}
	if params.Transactor == nil {
		return nil, fmt.Errorf("transactor is required")
	}
	return &Service{
		manager:    params.Manager,
		uow:        params.Uow,
		transactor: params.Transactor,
		logger:     logger.Named("object-service"),
	}, nil
}

func (s *Service) Get(ctx context.Context, cmd GetCommand) (*objectmodel.ArtifactObject, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}
	projectIdOpt, err := resolveProjectIdentifier(cmd.ProjectID, cmd.ProjectSlug)
	if err != nil {
		return nil, err
	}
	obj, err := s.uow.Objects().Get(ctx, objectrepo.WithIDs(cmd.ID), projectIdOpt)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, serviceerrors.NewNotFoundError("Object not found.")
		}
		s.logger.Error("failed to get object", zap.String("id", cmd.ID.String()), zap.Error(err))
		return nil, fmt.Errorf("failed to get object: %w", err)
	}
	return obj, nil
}

func (s *Service) List(ctx context.Context, cmd ListCommand) ([]*objectmodel.ArtifactObject, string, error) {
	if err := cmd.Validate(); err != nil {
		return nil, "", serviceerrors.NewValidationError("", err)
	}

	projectIdOpt, err := resolveProjectIdentifier(cmd.ProjectID, cmd.ProjectSlug)
	if err != nil {
		return nil, "", err
	}
	opt := []objectrepo.FilterOption{
		projectIdOpt,
		objectrepo.WithIDs(cmd.IDs...),
		objectrepo.WithOrder(cmd.OrderField, cmd.OrderDirection),
		objectrepo.WithPagination(cmd.PageSize, cmd.PageToken),
	}
	if cmd.Search != nil {
		opt = append(opt, objectrepo.WithSearch(*cmd.Search))
	}
	objects, token, err := s.uow.Objects().List(ctx, opt...)
	if err != nil {
		s.logger.Error("failed to list objects", zap.Error(err))
		return nil, "", fmt.Errorf("failed to list objects: %w", err)
	}
	return objects, token, nil
}

func (s *Service) Upload(ctx context.Context, cmd UploadCommand) (*objectmodel.ArtifactObject, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	project, err := s.getProject(ctx, cmd.ProjectID)
	if err != nil {
		return nil, err
	}
	if project.Status == projectmodel.StatusArchived {
		return nil, serviceerrors.NewConflictError("Cannot upload object; the project is archived.")
	}

	params := artifacts.UploadFromMultipartParams{
		UploadName: cmd.Name,
		ProjectID:  cmd.ProjectID,
		File:       cmd.File,
		SizeBytes:  cmd.SizeBytes,
	}
	info, err := s.manager.UploadFromMultipart(ctx, params)
	if err != nil {
		return nil, mapStorageError(err)
	}

	created, err := s.uow.Objects().Get(ctx, objectrepo.WithIDs(info.ID))
	if err != nil {
		s.logger.Error("failed to retrieve created object", zap.Error(err))
		return nil, fmt.Errorf("failed to retrieve created object: %w", err)
	}
	return created, nil
}

func (s *Service) Delete(ctx context.Context, cmd DeleteCommand) error {
	if err := cmd.Validate(); err != nil {
		return serviceerrors.NewValidationError("", err)
	}

	project, err := s.getProject(ctx, cmd.ProjectID)
	if err != nil {
		return err
	}
	if project.Status == projectmodel.StatusArchived {
		return serviceerrors.NewConflictError("Cannot delete object; the project is archived.")
	}

	object, err := s.uow.Objects().Get(ctx, objectrepo.WithIDs(cmd.ID))
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return serviceerrors.NewNotFoundError("Object not found.")
		}
		s.logger.Error("failed to get object", zap.String("id", cmd.ID.String()), zap.Error(err))
		return fmt.Errorf("failed to get object: %w", err)
	}

	if object.ProjectID != project.ID {
		return serviceerrors.NewConflictError("Object does not belong to the specified project.")
	}

	appVersionsCount, err := s.uow.AppVersions().Count(ctx, versionrepo.WithArtifactObjectIDs(cmd.ID))
	if err != nil {
		s.logger.Error("failed to count app versions referencing the object", zap.Error(err))
		return fmt.Errorf("failed to count app versions referencing the object: %w", err)
	}
	if appVersionsCount > 0 {
		return serviceerrors.NewConflictError("Cannot delete object; it is referenced by existing app versions.")
	}

	err = s.manager.Delete(ctx, cmd.ID)
	if err != nil {
		return mapStorageError(err)
	}
	return nil
}

func mapStorageError(err error) error {
	if err == nil {
		return nil
	}

	switch {
	case errors.Is(err, core.ErrSizeLimitExceeded):
		return serviceerrors.NewSizeLimitExceededError(err.Error())
	case errors.Is(err, core.ErrObjectNotFound):
		return serviceerrors.NewNotFoundError(err.Error())
	case errors.Is(err, core.ErrInvalidObjectRef):
		return serviceerrors.NewInvalidArgumentError(err.Error())
	case errors.Is(err, core.ErrDuplicateInput):
		return serviceerrors.NewAlreadyExistsError(err.Error())
	case errors.Is(err, core.ErrAmbiguousInput):
		return serviceerrors.NewInvalidArgumentError(err.Error())
	case errors.Is(err, core.ErrInvalidObjectFormat):
		return serviceerrors.NewValidationError(err.Error())
	default:
		return err
	}
}

func (s *Service) getProject(ctx context.Context, projectID uuid.UUID) (*projectmodel.Project, error) {
	project, err := s.uow.Projects().Get(ctx, projectrepo.WithIDs(projectID))
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, serviceerrors.NewNotFoundError("Project not found.")
		}
		s.logger.Error("failed to get project", zap.String("id", projectID.String()), zap.Error(err))
		return nil, fmt.Errorf("failed to get project: %w", err)
	}
	return project, nil
}
