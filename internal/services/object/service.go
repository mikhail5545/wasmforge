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

	versionrepo "github.com/mikhail5545/wasmforge/internal/database/app/version"
	objectrepo "github.com/mikhail5545/wasmforge/internal/database/storage/object"
	serviceerrors "github.com/mikhail5545/wasmforge/internal/errors"
	objectmodel "github.com/mikhail5545/wasmforge/internal/models/storage/object"
	"github.com/mikhail5545/wasmforge/internal/storage/artifacts"
	"github.com/mikhail5545/wasmforge/internal/storage/core"
	"go.uber.org/zap"
)

type Service struct {
	manager        artifacts.Manager
	objectRepo     objectrepo.Repository
	appVersionRepo versionrepo.Repository
	logger         *zap.Logger
}

type ServiceParams struct {
	Manager        artifacts.Manager
	ObjectRepo     objectrepo.Repository
	AppVersionRepo versionrepo.Repository
}

func New(params ServiceParams, logger *zap.Logger) *Service {
	return &Service{
		manager:        params.Manager,
		objectRepo:     params.ObjectRepo,
		appVersionRepo: params.AppVersionRepo,
		logger:         logger.Named("object-service"),
	}
}

func (s *Service) Upload(ctx context.Context, cmd UploadCommand) (*objectmodel.ArtifactObject, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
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

	created, err := s.objectRepo.Get(ctx, objectrepo.WithIDs(info.ID))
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

	appVersionsCount, err := s.appVersionRepo.Count(ctx, versionrepo.WithArtifactObjectIDs(cmd.ID))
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
