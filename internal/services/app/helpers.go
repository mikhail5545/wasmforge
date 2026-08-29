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
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	apprepo "github.com/mikhail5545/wasmforge/internal/database/app"
	projectrepo "github.com/mikhail5545/wasmforge/internal/database/project"
	serviceerrors "github.com/mikhail5545/wasmforge/internal/errors"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	projectmodel "github.com/mikhail5545/wasmforge/internal/models/project"
	"github.com/mikhail5545/wasmforge/internal/util/patch"
	"go.uber.org/zap"
	"gorm.io/datatypes"
)

func applyPatch(app *appmodel.App, projectName string, cmd UpdateCommand) (*appmodel.App, []string, error) {
	candidate := *app
	fields := make([]string, 0)

	if cmd.Name.Set {
		if cmd.Name.Value == nil {
			return nil, nil, fmt.Errorf("name cannot be nil")
		}
		candidate.Name = *cmd.Name.Value
		fields = append(fields, "name")
	}
	if cmd.Description.Set {
		candidate.Description = cmd.Description.Value
		fields = append(fields, "description")
	}
	if cmd.Icon.Set {
		candidate.Icon = cmd.Icon.Value
		fields = append(fields, "icon")
	}
	if cmd.Slug.Set {
		if cmd.Slug.Value == nil {
			return nil, nil, fmt.Errorf("slug cannot be nil")
		}
		candidate.Slug = *cmd.Slug.Value
		fields = append(fields, "slug")
	} else if cmd.RegenerateSlug {
		targetName := candidate.Name
		if cmd.Name.Set && cmd.Name.Value != nil {
			targetName = *cmd.Name.Value
		}
		candidate.Slug = patch.GenerateSlug(nil, targetName, projectName)
		fields = append(fields, "slug")
	}
	if cmd.Metadata.Set {
		if cmd.Metadata.Value == nil {
			candidate.Metadata = nil
		} else {
			candidate.Metadata = datatypes.JSON(*cmd.Metadata.Value)
		}
		fields = append(fields, "metadata")
	}
	return &candidate, fields, nil
}

func (s *Service) getApp(ctx context.Context, txRepo apprepo.Repository, id uuid.UUID) (*appmodel.App, error) {
	app, err := txRepo.Get(ctx, apprepo.WithIDs(id), apprepo.WithStatuses(appmodel.StatusActive, appmodel.StatusArchived))
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, serviceerrors.NewNotFoundError("App not found.")
		}
		s.logger.Error("failed to get app", zap.Error(err), zap.String("app_id", id.String()))
		return nil, fmt.Errorf("failed to get app: %w", err)
	}
	return app, nil
}

func (s *Service) getProject(ctx context.Context, txRepo projectrepo.Repository, id uuid.UUID) (*projectmodel.Project, error) {
	project, err := txRepo.Get(ctx, projectrepo.WithIDs(id), projectrepo.WithStatuses(projectmodel.StatusActive, projectmodel.StatusArchived))
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, serviceerrors.NewNotFoundError("Project not found.")
		}
		s.logger.Error("failed to get project", zap.Error(err), zap.String("project_id", id.String()))
		return nil, fmt.Errorf("failed to get project: %w", err)
	}
	return project, nil
}

func (s *Service) refetchApp(ctx context.Context, txRepo apprepo.Repository, id uuid.UUID) (*appmodel.App, error) {
	app, err := txRepo.Get(ctx, apprepo.WithIDs(id), apprepo.WithStatuses(appmodel.StatusActive, appmodel.StatusArchived))
	if err != nil {
		s.logger.Error("failed to refetch app", zap.Error(err), zap.String("app_id", id.String()))
		return nil, fmt.Errorf("failed to refetch app: %w", err)
	}
	return app, nil
}

func disambiguateIdentifier(cmd GetCommand) ([]apprepo.FilterOption, error) {
	if cmd.ID != nil {
		return []apprepo.FilterOption{apprepo.WithIDs(*cmd.ID)}, nil
	}
	if cmd.ProjectID != nil && cmd.Slug != nil {
		return []apprepo.FilterOption{
			apprepo.WithProjectIDs(*cmd.ProjectID),
			apprepo.WithSlugs(*cmd.Slug),
		}, nil
	}
	return nil, fmt.Errorf("exactly one identifier must be provided")
}
