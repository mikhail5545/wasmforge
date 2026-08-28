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
	objectrepo "github.com/mikhail5545/wasmforge/internal/database/storage/object"
	serviceerrors "github.com/mikhail5545/wasmforge/internal/errors"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	versionmodel "github.com/mikhail5545/wasmforge/internal/models/app/version"
	objectmodel "github.com/mikhail5545/wasmforge/internal/models/storage/object"
	"go.uber.org/zap"
)

type Service struct {
	appVersionRepo versionrepo.Repository
	appRepo        apprepo.Repository
	objectRepo     objectrepo.Repository
	logger         *zap.Logger
}

type ServiceParams struct {
	AppVersionRepo versionrepo.Repository
	AppRepo        apprepo.Repository
	ObjectRepo     objectrepo.Repository
}

func New(params ServiceParams, logger *zap.Logger) *Service {
	return &Service{
		appVersionRepo: params.AppVersionRepo,
		appRepo:        params.AppRepo,
		objectRepo:     params.ObjectRepo,
		logger:         logger.Named("app-version-service"),
	}
}

func (s *Service) Get(ctx context.Context, cmd GetCommand) (*versionmodel.AppVersion, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	opt, err := disambiguateIdentifier(cmd)
	if err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}
	opt = append(opt, versionrepo.WithPreloads(versionrepo.PreloadArtifact))

	version, err := s.appVersionRepo.Get(ctx, opt...)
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

	opt := []versionrepo.FilterOption{
		versionrepo.WithIDs(cmd.IDs...),
		versionrepo.WithAppIDs(cmd.AppIDs...),
		versionrepo.WithArtifactObjectIDs(cmd.ArtifactObjectIDs...),
		versionrepo.WithKinds(cmd.Kinds...),
		versionrepo.WithEntrypoints(cmd.Entrypoints...),
		versionrepo.WithOrder(cmd.OrderField, cmd.OrderDirection),
		versionrepo.WithPagination(cmd.PageSize, cmd.PageToken),
		versionrepo.WithPreloads(versionrepo.PreloadArtifact),
	}
	versions, nextPageToken, err := s.appVersionRepo.List(ctx, opt...)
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
	err := s.appVersionRepo.Transaction(ctx, func(txRepo versionrepo.Repository) error {
		txAppRepo := s.appRepo.WithTx(txRepo)
		txObjectRepo := s.objectRepo.WithTx(txRepo)

		app, err := s.lockApp(ctx, txAppRepo, cmd.AppID, apprepo.WithFields("id", "status"))
		if err != nil {
			return err
		}
		if app.Status == appmodel.StatusArchived {
			return serviceerrors.NewConflictError("Cannot create version for archived app.")
		}

		object, err := s.lockObject(ctx, txObjectRepo, cmd.ArtifactObjectID)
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
		if err := txRepo.Create(ctx, version); err != nil {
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
		if err := txRepo.CreateArtifact(ctx, artifact); err != nil {
			s.logger.Error("failed to create app version artifact", zap.Error(err),
				zap.String("app_version_id", version.ID.String()),
				zap.String("artifact_object_id", cmd.ArtifactObjectID.String()))
			return fmt.Errorf("failed to create app version artifact: %w", err)
		}

		created, err = s.refetchVersion(ctx, txRepo, version.ID)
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

	return s.appVersionRepo.Transaction(ctx, func(txRepo versionrepo.Repository) error {
		txAppRepo := s.appRepo.WithTx(txRepo)

		version, err := s.lockVersion(ctx, txRepo, cmd.ID)
		if err != nil {
			return err
		}

		app, err := s.lockApp(ctx, txAppRepo, version.AppID, apprepo.WithFields("id", "status"))
		if err != nil {
			return err
		}
		if app.Status != appmodel.StatusArchived {
			return serviceerrors.NewConflictError("Cannot delete version for non-archived app.")
		}

		if err := txRepo.Delete(ctx, versionrepo.WithIDs(version.ID)); err != nil {
			s.logger.Error("failed to delete app version", zap.Error(err), zap.String("app_version_id", version.ID.String()))
			return fmt.Errorf("failed to delete app version: %w", err)
		}
		return nil
	})
}
