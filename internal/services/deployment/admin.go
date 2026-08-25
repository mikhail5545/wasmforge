package deployment

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	apprepo "github.com/mikhail5545/wasmforge/internal/database/app"
	deploymentrepo "github.com/mikhail5545/wasmforge/internal/database/deployment"
	revisionrepo "github.com/mikhail5545/wasmforge/internal/database/deployment/revision"
	serviceerrors "github.com/mikhail5545/wasmforge/internal/errors"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	deploymentmodel "github.com/mikhail5545/wasmforge/internal/models/deployment"
	revisionmodel "github.com/mikhail5545/wasmforge/internal/models/deployment/revision"
	"github.com/mikhail5545/wasmforge/internal/util/memory"
	uuidutil "github.com/mikhail5545/wasmforge/internal/util/uuid"
	"go.uber.org/zap"
)

func (s *Service) Get(ctx context.Context, req *deploymentmodel.GetRequest) (*deploymentmodel.Deployment, error) {
	if err := req.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	deployment, err := s.deploymentRepo.Get(ctx, deploymentrepo.WithIDs(uuid.MustParse(req.ID)))
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, serviceerrors.NewNotFoundError("Deployment not found", req.ID)
		}
		s.logger.Error("failed to get deployment", zap.Error(err), zap.String("deployment_id", req.ID))
		return nil, fmt.Errorf("get deployment: %w", err)
	}
	return deployment, nil
}

func (s *Service) List(ctx context.Context, req *deploymentmodel.ListRequest) ([]*deploymentmodel.Deployment, string, error) {
	if err := req.Validate(); err != nil {
		return nil, "", serviceerrors.NewValidationError("", err)
	}

	opts := []deploymentrepo.FilterOption{
		deploymentrepo.WithIDs(uuidutil.ParseValidSlice(req.IDs)...),
		deploymentrepo.WithAppIDs(uuidutil.ParseValidSlice(req.AppIDs)...),
		deploymentrepo.WithRouteIDs(uuidutil.ParseValidSlice(req.RouteIDs)...),
		deploymentrepo.WithAppVersionIDs(uuidutil.ParseValidSlice(req.AppVersionIDs)...),
		deploymentrepo.WithExecutionPhases(req.ExecutionPhases...),
		deploymentrepo.WithFailurePolicies(req.FailurePolicies...),
		deploymentrepo.WithOrder(req.OrderField, req.OrderDirection),
		deploymentrepo.WithPagination(req.PageSize, req.PageToken),
	}
	if req.Enabled != nil {
		opts = append(opts, deploymentrepo.WithEnabled(*req.Enabled))
	}
	deployments, nextPageToken, err := s.deploymentRepo.List(ctx, opts...)
	if err != nil {
		s.logger.Error("failed to list deployments", zap.Error(err))
		return nil, "", fmt.Errorf("list deployments: %w", err)
	}
	return deployments, nextPageToken, nil
}

func (s *Service) Create(ctx context.Context, req *deploymentmodel.CreateRequest) (*deploymentmodel.Deployment, error) {
	if err := req.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	var created *deploymentmodel.Deployment
	err := s.deploymentRepo.Transaction(ctx, func(txRepo deploymentrepo.Repository) error {
		txAppRepo := s.appRepo.WithTx(txRepo)

		app, err := txAppRepo.Get(ctx,
			apprepo.WithIDs(uuid.MustParse(req.AppID)),
			apprepo.WithStatuses(appmodel.StatusActive, appmodel.StatusArchived))
		if err != nil {
			if errors.Is(err, database.ErrNotFound) {
				return serviceerrors.NewNotFoundError("App not found", req.AppID)
			}
			s.logger.Error("failed to get app", zap.Error(err), zap.String("app_id", req.AppID))
			return fmt.Errorf("failed to get app: %w", err)
		}
		if app.Status == appmodel.StatusArchived {
			return serviceerrors.NewConflictError("Cannot create deployment for archived app")
		}

		deployment := &deploymentmodel.Deployment{
			AppID:                uuid.MustParse(req.AppID),
			RouteID:              uuid.MustParse(req.RouteID),
			Enabled:              false,
			ExecutionPhase:       req.ExecutionPhase,
			FailurePolicy:        req.FailurePolicy,
			AppVersionConstraint: req.AppVersionConstraint,
			Order:                req.Order,
			Config:               req.Config,
		}

		if req.Limits != nil {
			deployment.Limits = *req.Limits
		}
		if req.FailureResponse != nil {
			deployment.FailureResponse = *req.FailureResponse
		}

		if req.AppVersionID != nil {
			deployment.AppVersionID = memory.Ptr(uuid.MustParse(*req.AppVersionID))
		}

		if err := txRepo.Create(ctx, deployment); err != nil {
			s.logger.Error("failed to create deployment", zap.Error(err), zap.String("app_id", req.AppID), zap.String("route_id", req.RouteID))
			return fmt.Errorf("create deployment: %w", err)
		}

		if err := s.appendRevision(ctx, txRepo, deployment, revisionmodel.ActionCreated, nil); err != nil {
			return err
		}

		created = s.refetch(ctx, txRepo, deployment)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (s *Service) Update(ctx context.Context, req *deploymentmodel.UpdateRequest) (*deploymentmodel.Deployment, error) {
	if err := req.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	var updated *deploymentmodel.Deployment
	err := s.deploymentRepo.Transaction(ctx, func(txRepo deploymentrepo.Repository) error {
		deployment, err := txRepo.Get(ctx, deploymentrepo.WithIDs(uuid.MustParse(req.ID)))
		if err != nil {
			if errors.Is(err, database.ErrNotFound) {
				return serviceerrors.NewNotFoundError("Deployment not found", req.ID)
			}
			s.logger.Error("failed to get deployment", zap.Error(err), zap.String("deployment_id", req.ID))
			return fmt.Errorf("get deployment: %w", err)
		}
		if deployment.Enabled {
			return serviceerrors.NewConflictError("Deployment must be disabled before updating")
		}

		updates := buildUpdates(deployment, req)
		if len(updates) == 0 {
			updated = deployment
			return nil
		}

		if _, err := txRepo.Updates(ctx, updates, deploymentrepo.WithIDs(uuid.MustParse(req.ID))); err != nil {
			s.logger.Error("failed to update deployment", zap.Error(err), zap.String("deployment_id", req.ID))
			return fmt.Errorf("update deployment: %w", err)
		}

		updated = s.refetch(ctx, txRepo, deployment)

		snapshot, err := updated.EncodeSnapshot()
		if err != nil {
			return fmt.Errorf("encode deployment snapshot: %w", err)
		}
		revision := revisionmodel.DeploymentRevision{
			DeploymentID: updated.ID, Action: revisionmodel.ActionUpdated, Snapshot: snapshot,
		}
		if err := txRepo.AppendRevision(ctx, &revision); err != nil {
			s.logger.Error("failed to append deployment revision", zap.Error(err), zap.String("deployment_id", updated.ID.String()))
			return fmt.Errorf("append deployment revision: %w", err)
		}
		updated.Revision = revision.Number
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *Service) Enable(ctx context.Context, req *deploymentmodel.EnableRequest) (*deploymentmodel.Deployment, error) {
	if err := req.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	var applied *deploymentmodel.Deployment
	err := s.deploymentRepo.Transaction(ctx, func(txRepo deploymentrepo.Repository) error {
		txAppRepo := s.appRepo.WithTx(txRepo)

		deployment, err := txRepo.Get(ctx, deploymentrepo.WithIDs(uuid.MustParse(req.ID)))
		if err != nil {
			if errors.Is(err, database.ErrNotFound) {
				return serviceerrors.NewNotFoundError("Deployment not found", req.ID)
			}
			s.logger.Error("failed to get deployment", zap.Error(err), zap.String("deployment_id", req.ID))
			return fmt.Errorf("get deployment: %w", err)
		}
		if deployment.Enabled {
			return serviceerrors.NewConflictError("Deployment is already enabled.")
		}

		app, err := txAppRepo.Get(ctx,
			apprepo.WithIDs(deployment.AppID),
			apprepo.WithStatuses(appmodel.StatusActive, appmodel.StatusArchived),
			apprepo.WithFields("id", "status"))
		if err != nil {
			if errors.Is(err, database.ErrNotFound) {
				return serviceerrors.NewNotFoundError("App not found", deployment.AppID.String())
			}
			s.logger.Error("failed to get app", zap.Error(err), zap.String("app_id", deployment.AppID.String()))
			return fmt.Errorf("get app: %w", err)
		}
		if app.Status == appmodel.StatusArchived {
			return serviceerrors.NewConflictError("Cannot enable deployment for archived app")
		}

		previous := *deployment

		if _, err := txRepo.Enable(ctx, deploymentrepo.WithIDs(deployment.ID)); err != nil {
			s.logger.Error("failed to enable deployment", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("enable deployment: %w", err)
		}
		deployment.Enabled = true

		if err := s.appendRevision(ctx, txRepo, deployment, revisionmodel.ActionEnabled, nil); err != nil {
			return err
		}
		applied = deployment

		return s.rebuildOrCompensate(ctx, txRepo, deployment, &previous)
	})
	if err != nil {
		return nil, err
	}
	return applied, nil
}

func (s *Service) Disable(ctx context.Context, req *deploymentmodel.DisableRequest) (*deploymentmodel.Deployment, error) {
	if err := req.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	var applied *deploymentmodel.Deployment
	err := s.deploymentRepo.Transaction(ctx, func(txRepo deploymentrepo.Repository) error {
		deployment, err := txRepo.Get(ctx, deploymentrepo.WithIDs(uuid.MustParse(req.ID)))
		if err != nil {
			if errors.Is(err, database.ErrNotFound) {
				return serviceerrors.NewNotFoundError("Deployment not found", req.ID)
			}
			s.logger.Error("failed to get deployment", zap.Error(err), zap.String("deployment_id", req.ID))
			return fmt.Errorf("get deployment: %w", err)
		}
		if !deployment.Enabled {
			return serviceerrors.NewConflictError("Deployment is already disabled.")
		}

		previous := *deployment

		if _, err := txRepo.Disable(ctx, deploymentrepo.WithIDs(deployment.ID)); err != nil {
			s.logger.Error("failed to disable deployment", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("disable deployment: %w", err)
		}
		deployment.Enabled = false

		if err := s.appendRevision(ctx, txRepo, deployment, revisionmodel.ActionDisabled, nil); err != nil {
			return err
		}
		applied = deployment

		return s.rebuildOrCompensate(ctx, txRepo, deployment, &previous)
	})
	if err != nil {
		return nil, err
	}
	return applied, nil
}

func (s *Service) Delete(ctx context.Context, req *deploymentmodel.DeleteRequest) error {
	if err := req.Validate(); err != nil {
		return serviceerrors.NewValidationError("", err)
	}

	return s.deploymentRepo.Transaction(ctx, func(txRepo deploymentrepo.Repository) error {
		deployment, err := txRepo.Get(ctx, deploymentrepo.WithIDs(uuid.MustParse(req.ID)))
		if err != nil {
			if errors.Is(err, database.ErrNotFound) {
				return serviceerrors.NewNotFoundError("Deployment not found", req.ID)
			}
			s.logger.Error("failed to get deployment", zap.Error(err), zap.String("deployment_id", req.ID))
			return fmt.Errorf("get deployment: %w", err)
		}
		if deployment.Enabled {
			return serviceerrors.NewConflictError("Enabled deployments must be disabled before deletion")
		}

		if err := s.appendRevision(ctx, txRepo, deployment, revisionmodel.ActionDeleted, nil); err != nil {
			return err
		}
		if _, err := txRepo.Delete(ctx, deploymentrepo.WithIDs(deployment.ID)); err != nil {
			s.logger.Error("failed to delete deployment", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("delete deployment: %w", err)
		}
		return nil
	})
}

func (s *Service) Rollback(ctx context.Context, req *deploymentmodel.RollbackRequest) (*revisionmodel.DeploymentRevision, error) {
	if err := req.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	var revision *revisionmodel.DeploymentRevision
	err := s.deploymentRepo.Transaction(ctx, func(txRepo deploymentrepo.Repository) error {
		txRevisionRepo := s.revisionRepo.WithTx(txRepo)
		txAppRepo := s.appRepo.WithTx(txRepo)

		current, err := txRepo.Get(ctx, deploymentrepo.WithIDs(uuid.MustParse(req.ID)))
		if err != nil {
			if errors.Is(err, database.ErrNotFound) {
				return serviceerrors.NewNotFoundError("Deployment not found", req.ID)
			}
			s.logger.Error("failed to get deployment", zap.Error(err), zap.String("deployment_id", req.ID))
			return fmt.Errorf("get deployment: %w", err)
		}

		revision, err = txRevisionRepo.Get(ctx, revisionrepo.WithDeploymentIDs(current.ID), revisionrepo.WithNumbers(req.RevisionNumber))
		if err != nil {
			if errors.Is(err, database.ErrNotFound) {
				return serviceerrors.NewNotFoundError("Revision not found", req.RevisionNumber)
			}
			s.logger.Error("failed to get revision", zap.Error(err), zap.String("deployment_id", current.ID.String()), zap.Uint64("revision_number", req.RevisionNumber))
			return fmt.Errorf("get revision: %w", err)
		}

		snapshot, err := revision.DecodeSnapshot()
		if err != nil {
			return fmt.Errorf("decode snapshot: %w", err)
		}
		previous := *current
		snapshot.Apply(current)

		app, err := txAppRepo.Get(ctx,
			apprepo.WithIDs(current.AppID),
			apprepo.WithStatuses(appmodel.StatusActive, appmodel.StatusArchived),
			apprepo.WithFields("id", "status", "type"))
		if err != nil {
			if errors.Is(err, database.ErrNotFound) {
				return serviceerrors.NewNotFoundError("App not found", current.AppID.String())
			}
			s.logger.Error("failed to get app", zap.Error(err), zap.String("app_id", current.AppID.String()))
			return fmt.Errorf("get app: %w", err)
		}
		if app.Status == appmodel.StatusArchived {
			return serviceerrors.NewConflictError("Cannot rollback deployment for archived app")
		}

		if err := current.ValidateFor(app.Type); err != nil {
			return serviceerrors.NewValidationError("Invalid rollback target", err)
		}

		if err := txRepo.Update(ctx, current); err != nil {
			s.logger.Error("failed to update deployment", zap.Error(err), zap.String("deployment_id", current.ID.String()))
			return fmt.Errorf("update deployment: %w", err)
		}

		revision = &revisionmodel.DeploymentRevision{
			DeploymentID: current.ID,
			Action:       revisionmodel.ActionRolledBack,
			SourceNumber: &req.RevisionNumber,
		}
		snapshotJSON, err := current.EncodeSnapshot()
		if err != nil {
			return err
		}
		revision.Snapshot = snapshotJSON
		if err := txRepo.AppendRevision(ctx, revision); err != nil {
			s.logger.Error("failed to append deployment revision", zap.Error(err), zap.String("deployment_id", current.ID.String()))
			return fmt.Errorf("append deployment revision: %w", err)
		}
		current.Revision = revision.Number

		return s.rebuildOrCompensate(ctx, txRepo, current, &previous)
	})
	if err != nil {
		return nil, err
	}
	return revision, nil
}
