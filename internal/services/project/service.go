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
	"github.com/mikhail5545/wasmforge/internal/database/uow"
	serviceerrors "github.com/mikhail5545/wasmforge/internal/errors"
	projectmodel "github.com/mikhail5545/wasmforge/internal/models/project"
	"github.com/mikhail5545/wasmforge/internal/util/patch"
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
		return nil, fmt.Errorf("unit of work is required")
	}
	if params.Transactor == nil {
		return nil, fmt.Errorf("transactor is required")
	}
	if logger == nil {
		return nil, fmt.Errorf("logger is required")
	}
	return &Service{
		uow:        params.Uow,
		transactor: params.Transactor,
		logger:     logger.Named("project-service"),
	}, nil
}

func (s *Service) Get(ctx context.Context, cmd GetCommand) (*projectmodel.Project, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	id, err := disambiguateIdentifier(cmd)
	if err != nil {
		return nil, err
	}
	project, err := s.uow.Projects().Get(ctx, id)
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
	if cmd.Search != nil {
		opt = append(opt, projectrepo.WithSearch(*cmd.Search))
	}

	projects, nextPageToken, err := s.uow.Projects().List(ctx, opt...)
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
	err := s.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		slug := patch.GenerateSlug(cmd.Slug, cmd.Name)
		project := &projectmodel.Project{
			Slug:        slug,
			Name:        cmd.Name,
			Description: cmd.Description,
			Icon:        cmd.Icon,
		}

		if err := txUow.Projects().Create(ctx, project); err != nil {
			if errors.Is(err, database.ErrDuplicatedKey) {
				return serviceerrors.NewAlreadyExistsError("Project with the same slug already exists.")
			}
			s.logger.Error("failed to create project", zap.Error(err))
			return fmt.Errorf("failed to create project: %w", err)
		}

		refetched, err := s.refetchProject(ctx, txUow, project.ID)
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
	err := s.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		project, err := s.getProject(ctx, txUow, cmd.ID)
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

		if err := txUow.Projects().Update(ctx, fields, candidate, project.ID, project.Version); err != nil {
			if errors.Is(err, database.ErrDuplicatedKey) {
				return serviceerrors.NewAlreadyExistsError("Project with the same slug already exists.")
			}
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return serviceerrors.NewConflictError("Project has been modified by another process. Please refresh and try again.")
			}
			s.logger.Error("failed to update project", zap.Error(err))
			return fmt.Errorf("failed to update project: %w", err)
		}
		updated, err = s.refetchProject(ctx, txUow, project.ID)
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
	err := s.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		project, err := s.getProject(ctx, txUow, cmd.ID)
		if err != nil {
			return err
		}
		if project.Status == projectmodel.StatusArchived {
			return serviceerrors.NewConflictError("Project is already archived.")
		}

		enabledDeployments, err := txUow.Deployments().Count(ctx, deploymentrepo.WithProjectIDs(project.ID), deploymentrepo.WithEnabled(true))
		if err != nil {
			s.logger.Error("failed to count enabled deployments", zap.Error(err))
			return fmt.Errorf("failed to count enabled deployments: %w", err)
		}
		if enabledDeployments > 0 {
			return serviceerrors.NewConflictError("Project has enabled deployments and cannot be archived. Please disable or delete them first.")
		}

		if _, err := txUow.Apps().BatchArchive(ctx, apprepo.WithProjectIDs(project.ID)); err != nil {
			s.logger.Error("failed to archive apps", zap.Error(err))
			return fmt.Errorf("failed to archive apps: %w", err)
		}

		if err := txUow.Projects().Archive(ctx, project.ID, project.Version); err != nil {
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return serviceerrors.NewConflictError("Project has been modified by another process. Please refresh and try again.")
			}
			s.logger.Error("failed to archive project", zap.Error(err))
			return fmt.Errorf("failed to archive project: %w", err)
		}

		archived, err = s.refetchProject(ctx, txUow, project.ID)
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
	err := s.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		project, err := s.getProject(ctx, txUow, cmd.ID)
		if err != nil {
			return err
		}
		if project.Status != projectmodel.StatusArchived {
			return serviceerrors.NewConflictError("Project is not archived and cannot be restored.")
		}

		if err := txUow.Projects().Restore(ctx, project.ID, project.Version); err != nil {
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return serviceerrors.NewConflictError("Project has been modified by another process. Please refresh and try again.")
			}
			s.logger.Error("failed to restore project", zap.Error(err))
			return fmt.Errorf("failed to restore project: %w", err)
		}

		restored, err = s.refetchProject(ctx, txUow, project.ID)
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

	return s.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		project, err := s.getProject(ctx, txUow, cmd.ID)
		if err != nil {
			return err
		}
		if project.Status != projectmodel.StatusArchived {
			return serviceerrors.NewConflictError("Project is not archived and cannot be deleted. Please archive it first.")
		}

		enabledDeployments, err := txUow.Deployments().Count(ctx, deploymentrepo.WithProjectIDs(project.ID), deploymentrepo.WithEnabled(true))
		if err != nil {
			s.logger.Error("failed to count enabled deployments", zap.Error(err))
			return fmt.Errorf("failed to count enabled deployments: %w", err)
		}
		if enabledDeployments > 0 {
			return serviceerrors.NewConflictError("Project has enabled deployments and cannot be deleted. Please disable or delete them first.")
		}

		if err := txUow.AppVersions().Delete(ctx, versionrepo.WithProjectIDs(project.ID), versionrepo.WithForceBatch()); err != nil {
			s.logger.Error("failed to delete app versions", zap.Error(err))
			return fmt.Errorf("failed to delete app versions: %w", err)
		}

		if _, err := txUow.Apps().BatchDelete(ctx, apprepo.WithProjectIDs(project.ID)); err != nil {
			s.logger.Error("failed to delete apps", zap.Error(err))
			return fmt.Errorf("failed to delete apps: %w", err)
		}

		if err := txUow.Projects().Delete(ctx, project.ID, project.Version); err != nil {
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return serviceerrors.NewConflictError("Project has been modified by another process. Please refresh and try again.")
			}
			s.logger.Error("failed to delete project", zap.Error(err))
			return fmt.Errorf("failed to delete project: %w", err)
		}

		return nil
	})
}
