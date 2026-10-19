package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/mikhail5545/wasmforge/internal/database"
	apprepo "github.com/mikhail5545/wasmforge/internal/database/app"
	versionrepo "github.com/mikhail5545/wasmforge/internal/database/app/version"
	deploymentrepo "github.com/mikhail5545/wasmforge/internal/database/deployment"
	"github.com/mikhail5545/wasmforge/internal/database/uow"
	serviceerrors "github.com/mikhail5545/wasmforge/internal/errors"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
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
	return &Service{
		uow:        params.Uow,
		transactor: params.Transactor,
		logger:     logger.Named("app-service"),
	}, nil
}

func (s *Service) Get(ctx context.Context, cmd GetCommand) (*appmodel.App, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	opt, err := cmd.resolveIdentifiers()
	if err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}
	app, err := s.uow.Apps().Get(ctx, opt...)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, serviceerrors.NewNotFoundError("App not found.")
		}
		s.logger.Error("failed to get app", zap.Error(err))
		return nil, fmt.Errorf("failed to get app: %w", err)
	}
	return app, nil
}

func (s *Service) List(ctx context.Context, cmd ListCommand) ([]*appmodel.App, string, error) {
	if err := cmd.Validate(); err != nil {
		return nil, "", serviceerrors.NewValidationError("", err)
	}

	projectIdOpt, err := resolveProjectIdentifier(cmd.ProjectID, cmd.ProjectSlug)
	if err != nil {
		return nil, "", serviceerrors.NewValidationError("", err)
	}
	opt := []apprepo.FilterOption{
		projectIdOpt,
		apprepo.WithIDs(cmd.IDs...),
		apprepo.WithSlugs(cmd.Slugs...),
		apprepo.WithTypes(cmd.Types...),
		apprepo.WithStatuses(cmd.Statuses...),
		apprepo.WithPagination(cmd.PageSize, cmd.PageToken),
		apprepo.WithOrder(cmd.OrderField, cmd.OrderDirection),
	}
	if cmd.Search != nil {
		opt = append(opt, apprepo.WithSearch(*cmd.Search))
	}

	apps, nextPageToken, err := s.uow.Apps().List(ctx, opt...)
	if err != nil {
		s.logger.Error("failed to list apps", zap.Error(err))
		return nil, "", fmt.Errorf("failed to list apps: %w", err)
	}
	return apps, nextPageToken, nil
}

func (s *Service) Create(ctx context.Context, cmd CreateCommand) (*appmodel.App, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	var created *appmodel.App
	err := s.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {

		project, err := s.getProject(ctx, txUow, cmd.ProjectID)
		if err != nil {
			return err
		}
		if project.Status == projectmodel.StatusArchived {
			return serviceerrors.NewConflictError("Project is archived and cannot be modified.")
		}

		slug := patch.GenerateSlug(cmd.Slug, cmd.Name, project.Name)
		app := &appmodel.App{
			Slug:        slug,
			ProjectID:   project.ID,
			Name:        cmd.Name,
			Description: cmd.Description,
			Icon:        cmd.Icon,
			Type:        cmd.Type,
			Status:      appmodel.StatusActive,
		}
		if err := txUow.Apps().Create(ctx, app); err != nil {
			if errors.Is(err, database.ErrDuplicatedKey) {
				return serviceerrors.NewConflictError("App with the same slug already exists in the project.")
			}
			s.logger.Error("failed to create app", zap.Error(err), zap.String("project_id", project.ID.String()), zap.String("app_slug", slug))
			return fmt.Errorf("failed to create app: %w", err)
		}

		created, err = s.refetchApp(ctx, txUow, app.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (s *Service) Update(ctx context.Context, cmd UpdateCommand) (*appmodel.App, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	var updated *appmodel.App
	err := s.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		project, err := s.getProject(ctx, txUow, cmd.ProjectID)
		if err != nil {
			return err
		}
		if project.Status == projectmodel.StatusArchived {
			return serviceerrors.NewConflictError("Project is archived and cannot be modified.")
		}

		app, err := s.getApp(ctx, txUow, cmd.ID)
		if err != nil {
			return err
		}
		if app.Status == appmodel.StatusArchived {
			return serviceerrors.NewConflictError("App is archived and cannot be modified.")
		}
		if app.ProjectID != project.ID {
			return serviceerrors.NewConflictError("App does not belong to the specified project.")
		}

		candidate, fields, err := applyPatch(app, project.Name, cmd)
		if err != nil {
			return serviceerrors.NewValidationError("Failed to apply update.", err)
		}
		if err := candidate.Validate(); err != nil {
			return serviceerrors.NewValidationError("Failed to validate updated app.", err)
		}

		if err := txUow.Apps().Update(ctx, fields, candidate, app.ID, app.Version); err != nil {
			if errors.Is(err, database.ErrDuplicatedKey) {
				return serviceerrors.NewAlreadyExistsError("App with the same slug already exists in the project.")
			}
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return serviceerrors.NewConflictError("App has been modified by another process. Please refresh and retry.")
			}
			s.logger.Error("failed to update app", zap.Error(err), zap.String("app_id", app.ID.String()))
			return fmt.Errorf("failed to update app: %w", err)
		}

		updated, err = s.refetchApp(ctx, txUow, app.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *Service) Archive(ctx context.Context, cmd ArchiveCommand) (*appmodel.App, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	var archived *appmodel.App
	err := s.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		project, err := s.getProject(ctx, txUow, cmd.ProjectID)
		if err != nil {
			return err
		}
		if project.Status == projectmodel.StatusArchived {
			return serviceerrors.NewConflictError("Project is archived and cannot be modified.")
		}

		app, err := s.getApp(ctx, txUow, cmd.ID)
		if err != nil {
			return err
		}
		if app.Status == appmodel.StatusArchived {
			return serviceerrors.NewConflictError("App is already archived.")
		}
		if app.ProjectID != project.ID {
			return serviceerrors.NewConflictError("App does not belong to the specified project.")
		}

		enabledDeployments, err := txUow.Deployments().Count(ctx, deploymentrepo.WithAppIDs(app.ID), deploymentrepo.WithEnabled(true))
		if err != nil {
			s.logger.Error("failed to count enabled deployments for app", zap.Error(err), zap.String("app_id", app.ID.String()))
			return fmt.Errorf("failed to count enabled deployments for app: %w", err)
		}
		if enabledDeployments > 0 {
			return serviceerrors.NewConflictError(fmt.Sprintf("Cannot archive app with %d enabled deployments.", enabledDeployments))
		}

		if err := txUow.Apps().Archive(ctx, app.ID, app.Version); err != nil {
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return serviceerrors.NewConflictError("App has been modified by another process. Please refresh and retry.")
			}
			s.logger.Error("failed to archive app", zap.Error(err), zap.String("app_id", app.ID.String()))
			return fmt.Errorf("failed to archive app: %w", err)
		}

		archived, err = s.refetchApp(ctx, txUow, app.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return archived, nil
}

func (s *Service) Restore(ctx context.Context, cmd RestoreCommand) (*appmodel.App, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	var restored *appmodel.App
	err := s.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		project, err := s.getProject(ctx, txUow, cmd.ProjectID)
		if err != nil {
			return err
		}
		if project.Status == projectmodel.StatusArchived {
			return serviceerrors.NewConflictError("Cannot restore app because the project is archived.")
		}

		app, err := s.getApp(ctx, txUow, cmd.ID)
		if err != nil {
			return err
		}
		if app.Status != appmodel.StatusArchived {
			return serviceerrors.NewConflictError("App is not archived and cannot be restored.")
		}
		if app.ProjectID != project.ID {
			return serviceerrors.NewConflictError("App does not belong to the specified project.")
		}

		if err := txUow.Apps().Restore(ctx, app.ID, app.Version); err != nil {
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return serviceerrors.NewConflictError("App has been modified by another process. Please refresh and retry.")
			}
			s.logger.Error("failed to restore app", zap.Error(err), zap.String("app_id", app.ID.String()))
			return fmt.Errorf("failed to restore app: %w", err)
		}

		restored, err = s.refetchApp(ctx, txUow, app.ID)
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
		project, err := s.getProject(ctx, txUow, cmd.ProjectID)
		if err != nil {
			return err
		}
		if project.Status == projectmodel.StatusArchived {
			return serviceerrors.NewConflictError("Project is archived and cannot be modified.")
		}

		app, err := s.getApp(ctx, txUow, cmd.ID)
		if err != nil {
			return err
		}
		if app.Status != appmodel.StatusArchived {
			return serviceerrors.NewConflictError("App must be archived before deletion.")
		}
		if app.ProjectID != project.ID {
			return serviceerrors.NewConflictError("App does not belong to the specified project.")
		}

		if err := txUow.AppVersions().Delete(ctx, versionrepo.WithAppIDs(app.ID), versionrepo.WithForceBatch()); err != nil {
			s.logger.Error("failed to delete app versions", zap.Error(err), zap.String("app_id", app.ID.String()))
			return fmt.Errorf("failed to delete app versions: %w", err)
		}

		if _, err := txUow.Deployments().BatchDelete(ctx, deploymentrepo.WithAppIDs(app.ID), deploymentrepo.WithForceBatch()); err != nil {
			s.logger.Error("failed to delete app deployments", zap.Error(err), zap.String("app_id", app.ID.String()))
			return fmt.Errorf("failed to delete app deployments: %w", err)
		}

		if err := txUow.Apps().Delete(ctx, app.ID, app.Version); err != nil {
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return serviceerrors.NewConflictError("App has been modified by another process. Please refresh and retry.")
			}
			s.logger.Error("failed to delete app", zap.Error(err), zap.String("app_id", app.ID.String()))
			return fmt.Errorf("failed to delete app: %w", err)
		}
		return nil
	})
}
