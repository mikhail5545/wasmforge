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

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	apprepo "github.com/mikhail5545/wasmforge/internal/database/app"
	versionrepo "github.com/mikhail5545/wasmforge/internal/database/app/version"
	objectrepo "github.com/mikhail5545/wasmforge/internal/database/storage/object"
	"github.com/mikhail5545/wasmforge/internal/database/uow"
	serviceerrors "github.com/mikhail5545/wasmforge/internal/errors"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	versionmodel "github.com/mikhail5545/wasmforge/internal/models/app/version"
	objectmodel "github.com/mikhail5545/wasmforge/internal/models/storage/object"
	"go.uber.org/zap"
)

func (s *Service) getApp(ctx context.Context, txUow uow.UnitOfWork, id uuid.UUID, opt ...apprepo.FilterOption) (*appmodel.App, error) {
	app, err := txUow.Apps().Get(ctx, append(opt, apprepo.WithIDs(id), apprepo.WithStatuses(appmodel.StatusActive, appmodel.StatusArchived))...)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, serviceerrors.NewNotFoundError("App not found.")
		}
		s.logger.Error("failed to get app", zap.Error(err), zap.String("app_id", id.String()))
		return nil, fmt.Errorf("failed to get app: %w", err)
	}
	return app, nil
}

func (s *Service) getObject(ctx context.Context, txUow uow.UnitOfWork, id uuid.UUID) (*objectmodel.ArtifactObject, error) {
	object, err := txUow.Objects().Get(ctx, objectrepo.WithIDs(id))
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, serviceerrors.NewNotFoundError("Artifact object not found.")
		}
		s.logger.Error("failed to get artifact object", zap.Error(err), zap.String("object_id", id.String()))
		return nil, fmt.Errorf("failed to get artifact object: %w", err)
	}
	return object, nil
}

func (s *Service) getVersion(ctx context.Context, txUow uow.UnitOfWork, id uuid.UUID) (*versionmodel.AppVersion, error) {
	version, err := txUow.AppVersions().Get(ctx, versionrepo.WithIDs(id))
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, serviceerrors.NewNotFoundError("App version not found.")
		}
		s.logger.Error("failed to get app version", zap.Error(err), zap.String("version_id", id.String()))
		return nil, fmt.Errorf("failed to get app version: %w", err)
	}
	return version, nil
}

func (s *Service) refetchVersion(ctx context.Context, txUow uow.UnitOfWork, id uuid.UUID) (*versionmodel.AppVersion, error) {
	version, err := txUow.AppVersions().Get(ctx, versionrepo.WithIDs(id))
	if err != nil {
		s.logger.Error("failed to refetch app version", zap.Error(err), zap.String("version_id", id.String()))
		return nil, fmt.Errorf("failed to refetch app version: %w", err)
	}
	return version, nil
}

func disambiguateIdentifier(cmd GetCommand) ([]versionrepo.FilterOption, error) {
	if cmd.ID != nil {
		return []versionrepo.FilterOption{versionrepo.WithIDs(*cmd.ID)}, nil
	}
	if cmd.AppID != nil && cmd.Version != nil {
		return []versionrepo.FilterOption{
			versionrepo.WithAppIDs(*cmd.AppID),
			versionrepo.WithVersions(*cmd.Version),
		}, nil
	}
	return nil, fmt.Errorf("either ID or (AppID and Version) must be provided")
}
