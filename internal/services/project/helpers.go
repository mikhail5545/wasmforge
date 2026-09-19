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

package project

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	projectrepo "github.com/mikhail5545/wasmforge/internal/database/project"
	"github.com/mikhail5545/wasmforge/internal/database/uow"
	serviceerrors "github.com/mikhail5545/wasmforge/internal/errors"
	projectmodel "github.com/mikhail5545/wasmforge/internal/models/project"
	"github.com/mikhail5545/wasmforge/internal/util/patch"
	"go.uber.org/zap"
)

func (s *Service) getProject(ctx context.Context, txUow uow.UnitOfWork, id uuid.UUID) (*projectmodel.Project, error) {
	project, err := txUow.Projects().Get(ctx, projectrepo.WithIDs(id), projectrepo.WithStatuses(projectmodel.StatusActive, projectmodel.StatusArchived))
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, serviceerrors.NewNotFoundError("Project not found.")
		}
		s.logger.Error("failed to lock project", zap.Error(err))
		return nil, fmt.Errorf("failed to lock project: %w", err)
	}
	return project, nil
}

func (s *Service) refetchProject(ctx context.Context, txUow uow.UnitOfWork, id uuid.UUID) (*projectmodel.Project, error) {
	project, err := txUow.Projects().Get(ctx, projectrepo.WithIDs(id), projectrepo.WithStatuses(projectmodel.StatusActive, projectmodel.StatusArchived))
	if err != nil {
		s.logger.Error("failed to refetch project", zap.Error(err))
		return nil, fmt.Errorf("failed to refetch project: %w", err)
	}
	return project, nil
}

func applyPatch(project *projectmodel.Project, cmd *UpdateCommand) (*projectmodel.Project, []string, error) {
	fields := make([]string, 0)
	candidate := *project

	if cmd.Name.Set {
		if cmd.Name.Value == nil {
			return nil, nil, fmt.Errorf("name cannot be nil")
		}
		candidate.Name = *cmd.Name.Value
		fields = append(fields, "name")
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
		candidate.Slug = patch.GenerateSlug(nil, targetName)
		fields = append(fields, "slug")
	}
	if cmd.Description.Set {
		candidate.Description = cmd.Description.Value
		fields = append(fields, "description")
	}
	if cmd.Icon.Set {
		candidate.Icon = cmd.Icon.Value
		fields = append(fields, "icon")
	}
	return &candidate, fields, nil
}

func disambiguateIdentifier(cmd GetCommand) (projectrepo.FilterOption, error) {
	if cmd.ID != nil {
		return projectrepo.WithIDs(*cmd.ID), nil
	}
	if cmd.Slug != nil {
		return projectrepo.WithSlugs(*cmd.Slug), nil
	}
	return nil, serviceerrors.NewValidationError("either ID or Slug must be provided")
}
