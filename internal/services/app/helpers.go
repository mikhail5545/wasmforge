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
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	apprepo "github.com/mikhail5545/wasmforge/internal/database/app"
	projectrepo "github.com/mikhail5545/wasmforge/internal/database/project"
	"github.com/mikhail5545/wasmforge/internal/database/uow"
	serviceerrors "github.com/mikhail5545/wasmforge/internal/errors"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	projectmodel "github.com/mikhail5545/wasmforge/internal/models/project"
	"github.com/mikhail5545/wasmforge/internal/util/patch"
	"go.uber.org/zap"
	"gorm.io/datatypes"
)

func applyPatch(app *appmodel.App, projectName string, cmd UpdateCommand) (*appmodel.App, []string, error) {
	candidate := *app

	if cmd.Name.Set {
		if cmd.Name.Value == nil {
			return nil, nil, fmt.Errorf("name cannot be nil")
		}
		candidate.Name = *cmd.Name.Value
	}
	if cmd.Description.Set {
		candidate.Description = cmd.Description.Value
	}
	if cmd.Icon.Set {
		candidate.Icon = cmd.Icon.Value
	}
	if cmd.Slug.Set {
		if cmd.Slug.Value == nil {
			return nil, nil, fmt.Errorf("slug cannot be nil")
		}
		candidate.Slug = *cmd.Slug.Value
	} else if cmd.RegenerateSlug {
		targetName := candidate.Name
		if cmd.Name.Set && cmd.Name.Value != nil {
			targetName = *cmd.Name.Value
		}
		candidate.Slug = patch.GenerateSlug(nil, targetName, projectName)
	}
	if cmd.Metadata.Set {
		if cmd.Metadata.Value == nil {
			candidate.Metadata = nil
		} else {
			candidate.Metadata = datatypes.JSON(*cmd.Metadata.Value)
		}
	}
	fields, err := diffApps(app, &candidate)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to diff apps: %w", err)
	}
	return &candidate, fields, nil
}

func diffApps(before, after *appmodel.App) ([]string, error) {
	var fields []string
	if before.Name != after.Name {
		fields = append(fields, "name")
	}
	if !reflect.DeepEqual(before.Description, after.Description) {
		fields = append(fields, "description")
	}
	if !reflect.DeepEqual(before.Icon, after.Icon) {
		fields = append(fields, "icon")
	}
	if before.Slug != after.Slug {
		fields = append(fields, "slug")
	}
	equal, err := patch.EqualJSON(json.RawMessage(before.Metadata), json.RawMessage(after.Metadata))
	if err != nil {
		return nil, err
	}
	if !equal {
		fields = append(fields, "metadata")
	}
	return fields, nil
}

func (s *Service) getApp(ctx context.Context, txUow uow.UnitOfWork, id uuid.UUID) (*appmodel.App, error) {
	app, err := txUow.Apps().Get(ctx, apprepo.WithIDs(id), apprepo.WithStatuses(appmodel.StatusActive, appmodel.StatusArchived))
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, serviceerrors.NewNotFoundError("App not found.")
		}
		s.logger.Error("failed to get app", zap.Error(err), zap.String("app_id", id.String()))
		return nil, fmt.Errorf("failed to get app: %w", err)
	}
	return app, nil
}

func (s *Service) getProject(ctx context.Context, txUow uow.UnitOfWork, id uuid.UUID) (*projectmodel.Project, error) {
	project, err := txUow.Projects().Get(ctx, projectrepo.WithIDs(id), projectrepo.WithStatuses(projectmodel.StatusActive, projectmodel.StatusArchived))
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, serviceerrors.NewNotFoundError("Project not found.")
		}
		s.logger.Error("failed to get project", zap.Error(err), zap.String("project_id", id.String()))
		return nil, fmt.Errorf("failed to get project: %w", err)
	}
	return project, nil
}

func (s *Service) refetchApp(ctx context.Context, txUow uow.UnitOfWork, id uuid.UUID) (*appmodel.App, error) {
	app, err := txUow.Apps().Get(ctx, apprepo.WithIDs(id), apprepo.WithStatuses(appmodel.StatusActive, appmodel.StatusArchived))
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
