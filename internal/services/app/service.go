package app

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
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	projectmodel "github.com/mikhail5545/wasmforge/internal/models/project"
	"github.com/mikhail5545/wasmforge/internal/util/patch"
	"go.uber.org/zap"
)

type Service struct {
	appRepo        apprepo.Repository
	appVersionRepo versionrepo.Repository
	projectRepo    projectrepo.Repository
	deploymentRepo deploymentrepo.Repository
	logger         *zap.Logger
}

type ServiceParams struct {
	AppRepo        apprepo.Repository
	AppVersionRepo versionrepo.Repository
	ProjectRepo    projectrepo.Repository
	DeploymentRepo deploymentrepo.Repository
}

func New(params ServiceParams, logger *zap.Logger) *Service {
	return &Service{
		appRepo:        params.AppRepo,
		appVersionRepo: params.AppVersionRepo,
		projectRepo:    params.ProjectRepo,
		deploymentRepo: params.DeploymentRepo,
		logger:         logger.Named("app-service"),
	}
}

func (s *Service) Get(ctx context.Context, cmd GetCommand) (*appmodel.App, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	opt, err := disambiguateIdentifier(cmd)
	if err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}
	opt = append(opt, apprepo.WithStatuses(cmd.Statuses...))
	app, err := s.appRepo.Get(ctx, opt...)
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

	opt := []apprepo.FilterOption{
		apprepo.WithIDs(cmd.IDs...),
		apprepo.WithProjectIDs(cmd.ProjectIDs...),
		apprepo.WithSlugs(cmd.Slugs...),
		apprepo.WithTypes(cmd.Types...),
		apprepo.WithStatuses(cmd.Statuses...),
		apprepo.WithPagination(cmd.PageSize, cmd.PageToken),
		apprepo.WithOrder(cmd.OrderField, cmd.OrderDirection),
	}

	apps, nextPageToken, err := s.appRepo.List(ctx, opt...)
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
	err := s.appRepo.Transaction(ctx, func(txRepo apprepo.Repository) error {
		txProjectRepo := s.projectRepo.WithTx(txRepo)

		project, err := s.getProject(ctx, txProjectRepo, cmd.ProjectID)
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
		if err := txRepo.Create(ctx, app); err != nil {
			if errors.Is(err, database.ErrDuplicatedKey) {
				return serviceerrors.NewConflictError("App with the same slug already exists in the project.")
			}
			s.logger.Error("failed to create app", zap.Error(err), zap.String("project_id", project.ID.String()), zap.String("app_slug", slug))
			return fmt.Errorf("failed to create app: %w", err)
		}

		created, err = s.refetchApp(ctx, txRepo, app.ID)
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
	err := s.appRepo.Transaction(ctx, func(txRepo apprepo.Repository) error {
		txProjectRepo := s.projectRepo.WithTx(txRepo)

		app, err := s.getApp(ctx, txRepo, cmd.ID)
		if err != nil {
			return err
		}
		if app.Status == appmodel.StatusArchived {
			return serviceerrors.NewConflictError("App is archived and cannot be modified.")
		}

		project, err := s.getProject(ctx, txProjectRepo, app.ProjectID)
		if err != nil {
			return err
		}
		if project.Status == projectmodel.StatusArchived {
			return serviceerrors.NewConflictError("Project is archived and cannot be modified.")
		}

		candidate, fields, err := applyPatch(app, project.Name, cmd)
		if err != nil {
			return serviceerrors.NewValidationError("Failed to apply update.", err)
		}
		if err := candidate.Validate(); err != nil {
			return serviceerrors.NewValidationError("Failed to validate updated app.", err)
		}

		if err := txRepo.Update(ctx, fields, candidate, app.ID, app.Version); err != nil {
			if errors.Is(err, database.ErrDuplicatedKey) {
				return serviceerrors.NewAlreadyExistsError("App with the same slug already exists in the project.")
			}
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return serviceerrors.NewConflictError("App has been modified by another process. Please refresh and retry.")
			}
			s.logger.Error("failed to update app", zap.Error(err), zap.String("app_id", app.ID.String()))
			return fmt.Errorf("failed to update app: %w", err)
		}

		updated, err = s.refetchApp(ctx, txRepo, app.ID)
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
	err := s.appRepo.Transaction(ctx, func(txRepo apprepo.Repository) error {
		txDeploymentRepo := s.deploymentRepo.WithTx(txRepo)

		app, err := s.getApp(ctx, txRepo, cmd.ID)
		if err != nil {
			return err
		}
		if app.Status == appmodel.StatusArchived {
			return serviceerrors.NewConflictError("App is already archived.")
		}

		enabledDeployments, err := txDeploymentRepo.Count(ctx, deploymentrepo.WithAppIDs(app.ID), deploymentrepo.WithEnabled(true))
		if err != nil {
			s.logger.Error("failed to count enabled deployments for app", zap.Error(err), zap.String("app_id", app.ID.String()))
			return fmt.Errorf("failed to count enabled deployments for app: %w", err)
		}
		if enabledDeployments > 0 {
			return serviceerrors.NewConflictError(fmt.Sprintf("Cannot archive app with %d enabled deployments.", enabledDeployments))
		}

		if err := txRepo.Archive(ctx, app.ID, app.Version); err != nil {
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return serviceerrors.NewConflictError("App has been modified by another process. Please refresh and retry.")
			}
			s.logger.Error("failed to archive app", zap.Error(err), zap.String("app_id", app.ID.String()))
			return fmt.Errorf("failed to archive app: %w", err)
		}

		archived, err = s.refetchApp(ctx, txRepo, app.ID)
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
	err := s.appRepo.Transaction(ctx, func(txRepo apprepo.Repository) error {
		txProjectRepo := s.projectRepo.WithTx(txRepo)

		app, err := s.getApp(ctx, txRepo, cmd.ID)
		if err != nil {
			return err
		}
		if app.Status != appmodel.StatusArchived {
			return serviceerrors.NewConflictError("App is not archived and cannot be restored.")
		}

		project, err := s.getProject(ctx, txProjectRepo, app.ProjectID)
		if err != nil {
			return err
		}
		if project.Status == projectmodel.StatusArchived {
			return serviceerrors.NewConflictError("Cannot restore app because the project is archived.")
		}

		if err := txRepo.Restore(ctx, app.ID, app.Version); err != nil {
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return serviceerrors.NewConflictError("App has been modified by another process. Please refresh and retry.")
			}
			s.logger.Error("failed to restore app", zap.Error(err), zap.String("app_id", app.ID.String()))
			return fmt.Errorf("failed to restore app: %w", err)
		}

		restored, err = s.refetchApp(ctx, txRepo, app.ID)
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

	return s.appRepo.Transaction(ctx, func(txRepo apprepo.Repository) error {
		txAppVersionRepo := s.appVersionRepo.WithTx(txRepo)
		txDeploymentRepo := s.deploymentRepo.WithTx(txRepo)

		app, err := s.getApp(ctx, txRepo, cmd.ID)
		if err != nil {
			return err
		}
		if app.Status != appmodel.StatusArchived {
			return serviceerrors.NewConflictError("App must be archived before deletion.")
		}

		if err := txAppVersionRepo.Delete(ctx, versionrepo.WithAppIDs(app.ID), versionrepo.WithForceBatch()); err != nil {
			s.logger.Error("failed to delete app versions", zap.Error(err), zap.String("app_id", app.ID.String()))
			return fmt.Errorf("failed to delete app versions: %w", err)
		}

		if _, err := txDeploymentRepo.BatchDelete(ctx, deploymentrepo.WithAppIDs(app.ID), deploymentrepo.WithForceBatch()); err != nil {
			s.logger.Error("failed to delete app deployments", zap.Error(err), zap.String("app_id", app.ID.String()))
			return fmt.Errorf("failed to delete app deployments: %w", err)
		}

		if err := txRepo.Delete(ctx, app.ID, app.Version); err != nil {
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return serviceerrors.NewConflictError("App has been modified by another process. Please refresh and retry.")
			}
			s.logger.Error("failed to delete app", zap.Error(err), zap.String("app_id", app.ID.String()))
			return fmt.Errorf("failed to delete app: %w", err)
		}
		return nil
	})
}
