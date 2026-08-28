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

	"github.com/mikhail5545/wasmforge/internal/database"
	apprepo "github.com/mikhail5545/wasmforge/internal/database/app"
	versionrepo "github.com/mikhail5545/wasmforge/internal/database/app/version"
	deploymentrepo "github.com/mikhail5545/wasmforge/internal/database/deployment"
	projectrepo "github.com/mikhail5545/wasmforge/internal/database/project"
	serviceerrors "github.com/mikhail5545/wasmforge/internal/errors"
	projectmodel "github.com/mikhail5545/wasmforge/internal/models/project"
	"github.com/mikhail5545/wasmforge/internal/util/patch"
	"go.uber.org/zap"
)

type Service struct {
	projectRepo    projectrepo.Repository
	deploymentRepo deploymentrepo.Repository
	appRepo        apprepo.Repository
	appVersionRepo versionrepo.Repository
	logger         *zap.Logger
}

type ServiceParams struct {
	ProjectRepo    projectrepo.Repository
	DeploymentRepo deploymentrepo.Repository
	AppRepo        apprepo.Repository
	AppVersionRepo versionrepo.Repository
}

func New(params ServiceParams, logger *zap.Logger) *Service {
	return &Service{
		projectRepo:    params.ProjectRepo,
		deploymentRepo: params.DeploymentRepo,
		appRepo:        params.AppRepo,
		appVersionRepo: params.AppVersionRepo,
		logger:         logger.Named("project-service"),
	}
}

func (s *Service) Get(ctx context.Context, cmd GetCommand) (*projectmodel.Project, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	id, err := disambiguateIdentifier(cmd)
	if err != nil {
		return nil, err
	}
	project, err := s.projectRepo.Get(ctx, id, projectrepo.WithStatuses(cmd.Statuses...))
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, serviceerrors.NewNotFoundError("Project not found.")
		}
		s.logger.Error("failed to get project", zap.Error(err))
		return nil, fmt.Errorf("failed to get project: %w", err)
	}
	return project, nil
}

func (s *Service) List(ctx context.Context, cmd ListCommand) ([]*projectmodel.Project, string, error) {
	if err := cmd.Validate(); err != nil {
		return nil, "", serviceerrors.NewValidationError("", err)
	}

	opt := []projectrepo.FilterOption{
		projectrepo.WithIDs(cmd.IDs...),
		projectrepo.WithSlugs(cmd.Slugs...),
		projectrepo.WithStatuses(cmd.Statuses...),
		projectrepo.WithOrder(cmd.OrderField, cmd.OrderDirection),
		projectrepo.WithPagination(cmd.PageSize, cmd.PageToken),
	}

	projects, nextPageToken, err := s.projectRepo.List(ctx, opt...)
	if err != nil {
		s.logger.Error("failed to list projects", zap.Error(err))
		return nil, "", fmt.Errorf("failed to list projects: %w", err)
	}
	return projects, nextPageToken, nil
}

func (s *Service) Create(ctx context.Context, cmd CreateCommand) (*projectmodel.Project, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	var created *projectmodel.Project
	err := s.projectRepo.Transaction(ctx, func(txRepo projectrepo.Repository) error {
		slug := patch.GenerateSlug(cmd.Slug, cmd.Name)
		project := &projectmodel.Project{
			Slug:        slug,
			Name:        cmd.Name,
			Description: cmd.Description,
			Icon:        cmd.Icon,
		}

		if err := txRepo.Create(ctx, project); err != nil {
			if errors.Is(err, database.ErrDuplicatedKey) {
				return serviceerrors.NewAlreadyExistsError("Project with the same slug already exists.")
			}
			s.logger.Error("failed to create project", zap.Error(err))
			return fmt.Errorf("failed to create project: %w", err)
		}

		refetched, err := s.refetchProject(ctx, txRepo, project.ID)
		if err != nil {
			return err
		}
		created = refetched
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (s *Service) Update(ctx context.Context, cmd UpdateCommand) (*projectmodel.Project, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	var updated *projectmodel.Project
	err := s.projectRepo.Transaction(ctx, func(txRepo projectrepo.Repository) error {
		project, err := s.lockProject(ctx, txRepo, cmd.ID)
		if err != nil {
			return err
		}
		if project.Status == projectmodel.StatusArchived {
			return serviceerrors.NewConflictError("Project is archived and cannot be modified.")
		}

		candidate, fields, err := applyPatch(project, &cmd)
		if err != nil {
			return serviceerrors.NewValidationError("Failed to apply update.", err)
		}
		if err := candidate.Validate(); err != nil {
			return serviceerrors.NewValidationError("Invalid project data.", err)
		}

		if err := txRepo.Update(ctx, fields, candidate, project.ID); err != nil {
			if errors.Is(err, database.ErrDuplicatedKey) {
				return serviceerrors.NewAlreadyExistsError("Project with the same slug already exists.")
			}
			s.logger.Error("failed to update project", zap.Error(err))
			return fmt.Errorf("failed to update project: %w", err)
		}
		updated, err = s.refetchProject(ctx, txRepo, project.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *Service) Archive(ctx context.Context, cmd ArchiveCommand) (*projectmodel.Project, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	var archived *projectmodel.Project
	err := s.projectRepo.Transaction(ctx, func(txRepo projectrepo.Repository) error {
		txDeploymentRepo := s.deploymentRepo.WithTx(txRepo)
		txAppRepo := s.appRepo.WithTx(txRepo)

		project, err := s.lockProject(ctx, txRepo, cmd.ID)
		if err != nil {
			return err
		}
		if project.Status == projectmodel.StatusArchived {
			return serviceerrors.NewConflictError("Project is already archived.")
		}

		enabledDeployments, err := txDeploymentRepo.Count(ctx, deploymentrepo.WithProjectIDs(project.ID), deploymentrepo.WithEnabled(true))
		if err != nil {
			s.logger.Error("failed to count enabled deployments", zap.Error(err))
			return fmt.Errorf("failed to count enabled deployments: %w", err)
		}
		if enabledDeployments > 0 {
			return serviceerrors.NewConflictError("Project has enabled deployments and cannot be archived. Please disable or delete them first.")
		}

		if err := txAppRepo.Archive(ctx, apprepo.WithProjectIDs(project.ID), apprepo.WithForceBatch()); err != nil {
			s.logger.Error("failed to archive apps", zap.Error(err))
			return fmt.Errorf("failed to archive apps: %w", err)
		}

		if err := txRepo.Archive(ctx, projectrepo.WithIDs(project.ID)); err != nil {
			s.logger.Error("failed to archive project", zap.Error(err))
			return fmt.Errorf("failed to archive project: %w", err)
		}

		archived, err = s.refetchProject(ctx, txRepo, project.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return archived, nil
}

func (s *Service) Restore(ctx context.Context, cmd RestoreCommand) (*projectmodel.Project, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	var restored *projectmodel.Project
	err := s.projectRepo.Transaction(ctx, func(txRepo projectrepo.Repository) error {
		txAppRepo := s.appRepo.WithTx(txRepo)

		project, err := s.lockProject(ctx, txRepo, cmd.ID)
		if err != nil {
			return err
		}
		if project.Status != projectmodel.StatusArchived {
			return serviceerrors.NewConflictError("Project is not archived and cannot be restored.")
		}

		if err := txRepo.Restore(ctx, projectrepo.WithIDs(project.ID)); err != nil {
			s.logger.Error("failed to restore project", zap.Error(err))
			return fmt.Errorf("failed to restore project: %w", err)
		}

		if err := txAppRepo.Restore(ctx, apprepo.WithProjectIDs(project.ID), apprepo.WithForceBatch()); err != nil {
			s.logger.Error("failed to restore apps", zap.Error(err))
			return fmt.Errorf("failed to restore apps: %w", err)
		}

		restored, err = s.refetchProject(ctx, txRepo, project.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return restored, nil
}

func (s *Service) Delete(ctx context.Context, cmd DeleteCommand) error {
	if err := cmd.Validate(); err != nil {
		return serviceerrors.NewValidationError("", err)
	}

	return s.projectRepo.Transaction(ctx, func(txRepo projectrepo.Repository) error {
		txDeploymentRepo := s.deploymentRepo.WithTx(txRepo)
		txAppRepo := s.appRepo.WithTx(txRepo)
		txAppVersionRepo := s.appVersionRepo.WithTx(txRepo)

		project, err := s.lockProject(ctx, txRepo, cmd.ID)
		if err != nil {
			return err
		}
		if project.Status != projectmodel.StatusArchived {
			return serviceerrors.NewConflictError("Project is not archived and cannot be deleted. Please archive it first.")
		}

		enabledDeployments, err := txDeploymentRepo.Count(ctx, deploymentrepo.WithProjectIDs(project.ID), deploymentrepo.WithEnabled(true))
		if err != nil {
			s.logger.Error("failed to count enabled deployments", zap.Error(err))
			return fmt.Errorf("failed to count enabled deployments: %w", err)
		}
		if enabledDeployments > 0 {
			return serviceerrors.NewConflictError("Project has enabled deployments and cannot be deleted. Please disable or delete them first.")
		}

		if err := txAppVersionRepo.Delete(ctx, versionrepo.WithProjectIDs(project.ID), versionrepo.WithForceBatch()); err != nil {
			s.logger.Error("failed to delete app versions", zap.Error(err))
			return fmt.Errorf("failed to delete app versions: %w", err)
		}

		if err := txAppRepo.Delete(ctx, apprepo.WithProjectIDs(project.ID), apprepo.WithForceBatch()); err != nil {
			s.logger.Error("failed to delete apps", zap.Error(err))
			return fmt.Errorf("failed to delete apps: %w", err)
		}

		if err := txRepo.Delete(ctx, projectrepo.WithIDs(project.ID)); err != nil {
			s.logger.Error("failed to delete project", zap.Error(err))
			return fmt.Errorf("failed to delete project: %w", err)
		}

		return nil
	})
}
