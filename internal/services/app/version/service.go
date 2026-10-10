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

package version

import (
	"context"
	"errors"
	"fmt"

	"github.com/mikhail5545/wasmforge/internal/database"
	apprepo "github.com/mikhail5545/wasmforge/internal/database/app"
	versionrepo "github.com/mikhail5545/wasmforge/internal/database/app/version"
	"github.com/mikhail5545/wasmforge/internal/database/uow"
	serviceerrors "github.com/mikhail5545/wasmforge/internal/errors"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	versionmodel "github.com/mikhail5545/wasmforge/internal/models/app/version"
	objectmodel "github.com/mikhail5545/wasmforge/internal/models/storage/object"
	"go.uber.org/zap"
)

type Service struct {
	uow        uow.UnitOfWork
	transactor uow.Transactor
	logger     *zap.Logger
}

type ServiceParams struct {
	Uow        uow.UnitOfWork
	Transactor uow.Transactor
}

func New(params ServiceParams, logger *zap.Logger) (*Service, error) {
	if params.Uow == nil {
		return nil, errors.New("uow is required")
	}
	if params.Transactor == nil {
		return nil, errors.New("transactor is required")
	}
	return &Service{
		uow:        params.Uow,
		transactor: params.Transactor,
		logger:     logger.Named("app-version-service"),
	}, nil
}

func (s *Service) Get(ctx context.Context, cmd GetCommand) (*versionmodel.AppVersion, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	opt, err := cmd.resolveIdentifiers()
	if err != nil {
		return nil, err
	}
	opt = append(opt, versionrepo.WithPreloads(versionrepo.PreloadArtifact))

	version, err := s.uow.AppVersions().Get(ctx, opt...)
	if err != nil {
		s.logger.Error("failed to get app version", zap.Error(err))
		return nil, fmt.Errorf("failed to get app version: %w", err)
	}
	return version, nil
}

func (s *Service) List(ctx context.Context, cmd ListCommand) ([]*versionmodel.AppVersion, string, error) {
	if err := cmd.Validate(); err != nil {
		return nil, "", serviceerrors.NewValidationError("", err)
	}

	appIdOpt, err := resolveAppIdentifier(cmd.AppID, cmd.AppSlug)
	if err != nil {
		return nil, "", err
	}
	opt := []versionrepo.FilterOption{
		appIdOpt,
		versionrepo.WithIDs(cmd.IDs...),
		versionrepo.WithArtifactObjectIDs(cmd.ArtifactObjectIDs...),
		versionrepo.WithKinds(cmd.Kinds...),
		versionrepo.WithEntrypoints(cmd.Entrypoints...),
		versionrepo.WithOrder(cmd.OrderField, cmd.OrderDirection),
		versionrepo.WithPagination(cmd.PageSize, cmd.PageToken),
		versionrepo.WithPreloads(versionrepo.PreloadArtifact),
	}
	versions, nextPageToken, err := s.uow.AppVersions().List(ctx, opt...)
	if err != nil {
		s.logger.Error("failed to list app versions", zap.Error(err))
		return nil, "", fmt.Errorf("failed to list app versions: %w", err)
	}
	return versions, nextPageToken, nil
}

func (s *Service) Create(ctx context.Context, cmd CreateCommand) (*versionmodel.AppVersion, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	var created *versionmodel.AppVersion
	err := s.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		app, err := s.getApp(ctx, txUow, cmd.AppID, apprepo.WithFields("id", "status"))
		if err != nil {
			return err
		}
		if app.Status == appmodel.StatusArchived {
			return serviceerrors.NewConflictError("Cannot create version for archived app.")
		}

		object, err := s.getObject(ctx, txUow, cmd.ArtifactObjectID)
		if err != nil {
			return err
		}
		if object.Status != objectmodel.StatusValidated {
			return serviceerrors.NewConflictError("Artifact object is not validated.")
		}

		version := &versionmodel.AppVersion{
			AppID:   cmd.AppID,
			Version: cmd.Version,
		}
		if err := txUow.AppVersions().Create(ctx, version); err != nil {
			if errors.Is(err, database.ErrDuplicatedKey) {
				return serviceerrors.NewAlreadyExistsError("Version already exists for this app.")
			}
			s.logger.Error("failed to create app version", zap.Error(err), zap.String("app_id", cmd.AppID.String()), zap.String("version", cmd.Version))
			return fmt.Errorf("failed to create app version: %w", err)
		}

		artifact := &versionmodel.AppVersionArtifact{
			AppVersionID:     version.ID,
			ArtifactObjectID: cmd.ArtifactObjectID,
			Kind:             cmd.Kind,
			Entrypoint:       cmd.Entrypoint,
		}
		if err := txUow.AppVersions().CreateArtifact(ctx, artifact); err != nil {
			s.logger.Error("failed to create app version artifact", zap.Error(err),
				zap.String("app_version_id", version.ID.String()),
				zap.String("artifact_object_id", cmd.ArtifactObjectID.String()))
			return fmt.Errorf("failed to create app version artifact: %w", err)
		}

		created, err = s.refetchVersion(ctx, txUow, version.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (s *Service) Delete(ctx context.Context, cmd DeleteCommand) error {
	if err := cmd.Validate(); err != nil {
		return serviceerrors.NewValidationError("", err)
	}

	return s.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		app, err := s.getApp(ctx, txUow, cmd.AppID, apprepo.WithFields("id", "status"))
		if err != nil {
			return err
		}
		if app.Status != appmodel.StatusArchived {
			return serviceerrors.NewConflictError("Cannot delete version for non-archived app.")
		}

		version, err := s.getVersion(ctx, txUow, cmd.ID)
		if err != nil {
			return err
		}
		if version.AppID != app.ID {
			return serviceerrors.NewConflictError("Version does not belong to the specified app.")
		}

		if err := txUow.AppVersions().Delete(ctx, versionrepo.WithIDs(version.ID)); err != nil {
			s.logger.Error("failed to delete app version", zap.Error(err), zap.String("app_version_id", version.ID.String()))
			return fmt.Errorf("failed to delete app version: %w", err)
		}
		return nil
	})
}
