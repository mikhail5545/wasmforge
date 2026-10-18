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

package deployment

import (
	"context"
	"errors"
	"fmt"

	"github.com/mikhail5545/wasmforge/internal/database"
	apprepo "github.com/mikhail5545/wasmforge/internal/database/app"
	deploymentrepo "github.com/mikhail5545/wasmforge/internal/database/deployment"
	"github.com/mikhail5545/wasmforge/internal/database/sqltypes"
	"github.com/mikhail5545/wasmforge/internal/database/uow"
	serviceerrors "github.com/mikhail5545/wasmforge/internal/errors"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	deploymentmodel "github.com/mikhail5545/wasmforge/internal/models/deployment"
	revisionmodel "github.com/mikhail5545/wasmforge/internal/models/deployment/revision"
	"go.uber.org/zap"
	"gorm.io/datatypes"
)

func (s *Service) Get(ctx context.Context, cmd GetCommand) (*deploymentmodel.Deployment, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	deployment, err := s.uow.Deployments().Get(ctx, deploymentrepo.WithIDs(cmd.ID),
		deploymentrepo.WithPreloads(deploymentrepo.PreloadExecutionLimits, deploymentrepo.PreloadFailureResponse))
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, serviceerrors.NewNotFoundError("Deployment not found.")
		}
		s.logger.Error("failed to get deployment", zap.Error(err), zap.String("deployment_id", cmd.ID.String()))
		return nil, fmt.Errorf("get deployment: %w", err)
	}
	return deployment, nil
}

func (s *Service) List(ctx context.Context, cmd ListCommand) ([]*deploymentmodel.Deployment, string, error) {
	if err := cmd.Validate(); err != nil {
		return nil, "", serviceerrors.NewValidationError("", err)
	}

	opts := []deploymentrepo.FilterOption{
		deploymentrepo.WithIDs(cmd.IDs...),
		deploymentrepo.WithAppIDs(cmd.AppIDs...),
		deploymentrepo.WithRouteIDs(cmd.RouteIDs...),
		deploymentrepo.WithAppVersionIDs(cmd.AppVersionIDs...),
		deploymentrepo.WithProjectSlugs(cmd.ProjectSlugs...),
		deploymentrepo.WithExecutionPhases(cmd.ExecutionPhases...),
		deploymentrepo.WithFailurePolicies(cmd.FailurePolicies...),
		deploymentrepo.WithOrder(cmd.OrderField, cmd.OrderDirection),
		deploymentrepo.WithPagination(cmd.PageSize, cmd.PageToken),
		deploymentrepo.WithPreloads(deploymentrepo.PreloadExecutionLimits, deploymentrepo.PreloadFailureResponse),
	}
	if cmd.Enabled != nil {
		opts = append(opts, deploymentrepo.WithEnabled(*cmd.Enabled))
	}
	deployments, nextPageToken, err := s.uow.Deployments().List(ctx, opts...)
	if err != nil {
		s.logger.Error("failed to list deployments", zap.Error(err))
		return nil, "", fmt.Errorf("list deployments: %w", err)
	}
	return deployments, nextPageToken, nil
}

func (s *Service) Create(ctx context.Context, cmd CreateCommand) (*deploymentmodel.Deployment, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	var created *deploymentmodel.Deployment
	err := s.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		app, err := s.getApp(ctx, txUow, cmd.AppID)
		if err != nil {
			return err
		}
		if app.Status == appmodel.StatusArchived {
			return serviceerrors.NewConflictError("App is archived and cannot be modified.")
		}

		if cmd.AppVersionID != nil {
			if err := s.checkAppVersion(ctx, txUow, app.ID, *cmd.AppVersionID); err != nil {
				return err
			}
		}

		deployment, err := buildDeployment(cmd)
		if err != nil {
			s.logger.Error("failed to build deployment", zap.Error(err),
				zap.String("app_id", cmd.AppID.String()),
				zap.String("route_id", cmd.RouteID.String()))
			return fmt.Errorf("build deployment: %w", err)
		}
		if err := deployment.Validate(app.Type); err != nil {
			return serviceerrors.NewValidationError("Invalid deployment data.", err)
		}

		if err := txUow.Deployments().Create(ctx, deployment); err != nil {
			s.logger.Error("failed to create deployment", zap.Error(err),
				zap.String("app_id", cmd.AppID.String()),
				zap.String("route_id", cmd.RouteID.String()))
			return fmt.Errorf("create deployment: %w", err)
		}

		limits, err := s.createExecutionLimits(ctx, txUow, cmd.ExecutionLimits, deployment.ID)
		if err != nil {
			return err
		}
		failureResponse, err := s.createFailureResponse(ctx, txUow, cmd.FailureResponse, deployment.ID)
		if err != nil {
			return err
		}

		revision := revisionmodel.FromDeployment(deployment, revisionmodel.ActionCreated, nil)
		if err := txUow.DeploymentRevisions().Create(ctx, revision); err != nil {
			s.logger.Error("failed to create deployment revision", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("create deployment revision: %w", err)
		}

		revisionLimits := revisionmodel.ExecutionLimitsFromDeploymentLimits(limits, revision.ID)
		if err := txUow.DeploymentRevisions().CreateExecutionLimits(ctx, revisionLimits); err != nil {
			s.logger.Error("failed to create deployment revision execution limits", zap.Error(err), zap.String("deployment_id", deployment.ID.String()), zap.String("revision_id", revision.ID.String()))
			return fmt.Errorf("create deployment revision execution limits: %w", err)
		}
		revisionFailureResponse := revisionmodel.FailureResponseFromDeploymentFailureResponse(failureResponse, revision.ID)
		if err := txUow.DeploymentRevisions().CreateFailureResponse(ctx, revisionFailureResponse); err != nil {
			s.logger.Error("failed to create deployment revision failure response", zap.Error(err), zap.String("deployment_id", deployment.ID.String()), zap.String("revision_id", revision.ID.String()))
			return fmt.Errorf("create deployment revision failure response: %w", err)
		}

		created, err = s.refetchDeployment(ctx, txUow, deployment.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (s *Service) Update(ctx context.Context, cmd UpdateCommand) (*deploymentmodel.Deployment, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	var updated *deploymentmodel.Deployment
	err := s.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		deployment, err := s.getDeployment(ctx, txUow, cmd.ID)
		if err != nil {
			return err
		}
		if deployment.Enabled {
			return serviceerrors.NewConflictError("Deployment must be disabled before updating")
		}

		app, err := s.getApp(ctx, txUow, deployment.AppID, apprepo.WithFields("id", "status", "type"))
		if err != nil {
			return err
		}
		if app.Status == appmodel.StatusArchived {
			return serviceerrors.NewConflictError("Cannot update deployment for archived app.")
		}

		candidate, fields, err := applyPatch(deployment, cmd)
		if err != nil {
			return serviceerrors.NewValidationError("Failed to apply update patch.", err)
		}
		if err := candidate.Validate(app.Type); err != nil {
			return serviceerrors.NewValidationError("Invalid deployment data.", err)
		}

		if err := txUow.Deployments().Update(ctx, fields, candidate, deployment.ID, deployment.Version); err != nil {
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return serviceerrors.NewConflictError("Deployment has been modified by another process. Please refresh and try again.")
			}
			s.logger.Error("failed to update deployment", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("update deployment: %w", err)
		}

		revision := revisionmodel.FromDeployment(candidate, revisionmodel.ActionUpdated, nil)
		if err := txUow.DeploymentRevisions().Create(ctx, revision); err != nil {
			s.logger.Error("failed to create deployment revision", zap.Error(err), zap.String("deployment_id", candidate.ID.String()))
			return fmt.Errorf("create deployment revision: %w", err)
		}

		if err := s.copyDeploymentRelations(ctx, txUow, revision.ID, deployment.ID); err != nil {
			return err
		}

		updated, err = s.refetchDeployment(ctx, txUow, candidate.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *Service) Enable(ctx context.Context, cmd EnableCommand) (*deploymentmodel.Deployment, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	var applied *deploymentmodel.Deployment
	err := s.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		deployment, err := s.getDeployment(ctx, txUow, cmd.ID)
		if err != nil {
			return err
		}
		if deployment.Enabled {
			return serviceerrors.NewConflictError("Deployment is already enabled.")
		}

		app, err := s.getApp(ctx, txUow, deployment.AppID, apprepo.WithFields("id", "status"))
		if err != nil {
			return err
		}
		if app.Status == appmodel.StatusArchived {
			return serviceerrors.NewConflictError("Cannot enable deployment for archived app.")
		}

		if err := s.checkFailureResponse(ctx, txUow, deployment); err != nil {
			return err
		}

		if err := txUow.Deployments().Enable(ctx, deployment.ID, deployment.Version); err != nil {
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return serviceerrors.NewConflictError("Deployment has been modified by another process. Please refresh and try again.")
			}
			s.logger.Error("failed to enable deployment", zap.Error(err),
				zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("enable deployment: %w", err)
		}

		applied, err = s.refetchDeployment(ctx, txUow, deployment.ID)
		if err != nil {
			return err
		}

		revision := revisionmodel.FromDeployment(applied, revisionmodel.ActionEnabled, nil)
		if err := txUow.DeploymentRevisions().Create(ctx, revision); err != nil {
			s.logger.Error("failed to create deployment revision", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("create deployment revision: %w", err)
		}
		if err := s.copyDeploymentRelations(ctx, txUow, revision.ID, deployment.ID); err != nil {
			return err
		}

		return s.rebuildOrCompensate(ctx, txUow, applied, deployment)
	})
	if err != nil {
		return nil, err
	}
	return applied, nil
}

func (s *Service) Disable(ctx context.Context, cmd DisableCommand) (*deploymentmodel.Deployment, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	var applied *deploymentmodel.Deployment
	err := s.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		deployment, err := s.getDeployment(ctx, txUow, cmd.ID)
		if err != nil {
			return err
		}
		if !deployment.Enabled {
			return serviceerrors.NewConflictError("Deployment is already disabled.")
		}

		if err := txUow.Deployments().Disable(ctx, deployment.ID, deployment.Version); err != nil {
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return serviceerrors.NewConflictError("Deployment has been modified by another process. Please refresh and try again.")
			}
			s.logger.Error("failed to disable deployment", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("failed to disable deployment: %w", err)
		}

		applied, err = s.refetchDeployment(ctx, txUow, deployment.ID)
		if err != nil {
			return err
		}

		revision := revisionmodel.FromDeployment(applied, revisionmodel.ActionDisabled, nil)
		if err := txUow.DeploymentRevisions().Create(ctx, revision); err != nil {
			s.logger.Error("failed to create deployment revision", zap.Error(err), zap.String("deployment_id", applied.ID.String()))
			return fmt.Errorf("create deployment revision: %w", err)
		}
		if err := s.copyDeploymentRelations(ctx, txUow, revision.ID, applied.ID); err != nil {
			return err
		}

		return s.rebuildOrCompensate(ctx, txUow, applied, deployment)
	})
	if err != nil {
		return nil, err
	}
	return applied, nil
}

func (s *Service) Delete(ctx context.Context, cmd DeleteCommand) error {
	if err := cmd.Validate(); err != nil {
		return serviceerrors.NewValidationError("", err)
	}

	return s.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		deployment, err := s.getDeployment(ctx, txUow, cmd.ID)
		if err != nil {
			return err
		}
		if deployment.Enabled {
			return serviceerrors.NewConflictError("Enabled deployments must be disabled before deletion")
		}

		revision := revisionmodel.FromDeployment(deployment, revisionmodel.ActionDeleted, nil)
		if err := txUow.DeploymentRevisions().Create(ctx, revision); err != nil {
			s.logger.Error("failed to create deployment revision", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("create deployment revision: %w", err)
		}
		if err := s.copyDeploymentRelations(ctx, txUow, revision.ID, deployment.ID); err != nil {
			return err
		}

		if err := txUow.Deployments().Delete(ctx, deployment.ID, deployment.Version); err != nil {
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return serviceerrors.NewConflictError("Deployment has been modified by another process. Please refresh and try again.")
			}
			s.logger.Error("failed to delete deployment", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("delete deployment: %w", err)
		}
		return nil
	})
}

func (s *Service) Rollback(ctx context.Context, cmd RollbackCommand) (*deploymentmodel.Deployment, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	var applied *deploymentmodel.Deployment
	err := s.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		deployment, err := s.getDeployment(ctx, txUow, cmd.ID)
		if err != nil {
			return err
		}

		revision, err := s.getRevision(ctx, txUow, cmd.RevisionID)
		if err != nil {
			return err
		}
		if revision.DeploymentID != deployment.ID {
			return serviceerrors.NewValidationError("Revision does not belong to the specified deployment.", nil)
		}

		app, err := s.getApp(ctx, txUow, deployment.AppID, apprepo.WithFields("id", "status", "type"))
		if err != nil {
			return err
		}
		if app.Status == appmodel.StatusArchived {
			return serviceerrors.NewConflictError("Cannot rollback deployment for archived app.")
		}

		rollback := revision.Apply()
		if err := rollback.Validate(app.Type); err != nil {
			return serviceerrors.NewValidationError("Invalid rollback target", err)
		}
		if rollback.AppVersionID != nil {
			if err := s.checkAppVersion(ctx, txUow, app.ID, *rollback.AppVersionID); err != nil {
				return err
			}
		}

		fields := diffDeployment(deployment.Snapshot(), rollback.Snapshot())
		if err := txUow.Deployments().Update(ctx, fields, rollback, deployment.ID, deployment.Version); err != nil {
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return serviceerrors.NewConflictError("Deployment has been modified by another process. Please refresh and try again.")
			}
			s.logger.Error("failed to rollback deployment", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("failed to rollback deployment: %w", err)
		}

		if err := s.rollbackRelations(ctx, txUow, deployment.ID, revision.ID); err != nil {
			return err
		}

		newRevision := revisionmodel.FromDeployment(rollback, revisionmodel.ActionRolledBack, &revision.ID)
		if err := txUow.DeploymentRevisions().Create(ctx, newRevision); err != nil {
			s.logger.Error("failed to create deployment revision", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("create deployment revision: %w", err)
		}
		if err := s.copyDeploymentRelations(ctx, txUow, newRevision.ID, deployment.ID); err != nil {
			return err
		}

		applied, err = s.refetchDeployment(ctx, txUow, deployment.ID)
		if err != nil {
			return err
		}
		return s.rebuildOrCompensate(ctx, txUow, applied, deployment)
	})
	if err != nil {
		return nil, err
	}
	return applied, nil
}

func (s *Service) CreateOrReplaceExecutionLimits(ctx context.Context, cmd CreateOrReplaceExecutionLimitsCommand) (*deploymentmodel.Deployment, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	var updated *deploymentmodel.Deployment
	err := s.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		deployment, err := s.getDeployment(ctx, txUow, cmd.ID)
		if err != nil {
			return err
		}

		app, err := s.getApp(ctx, txUow, deployment.AppID, apprepo.WithFields("id", "status", "type"))
		if err != nil {
			return err
		}
		if app.Status == appmodel.StatusArchived {
			return serviceerrors.NewConflictError("Cannot update execution limits for archived app.")
		}

		limits := &deploymentmodel.ExecutionLimits{
			DeploymentID:         deployment.ID,
			MaxMemoryBytes:       cmd.MaxMemoryBytes,
			TimeoutMS:            cmd.TimeoutMS,
			Fuel:                 cmd.Fuel,
			MaxRequestBodyBytes:  cmd.MaxRequestBodyBytes,
			MaxResponseBodyBytes: cmd.MaxResponseBodyBytes,
			MaxHostCalls:         cmd.MaxHostCalls,
			MaxConcurrency:       cmd.MaxConcurrency,
		}
		if err := limits.Validate(); err != nil {
			return serviceerrors.NewValidationError("Invalid execution limits data.", err)
		}

		if err := txUow.Deployments().UpsertExecutionLimits(ctx, limits); err != nil {
			s.logger.Error("failed to create or replace execution limits", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("create or replace execution limits: %w", err)
		}

		revision := revisionmodel.FromDeployment(deployment, revisionmodel.ActionUpdated, nil)
		if err := txUow.DeploymentRevisions().Create(ctx, revision); err != nil {
			s.logger.Error("failed to create deployment revision", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("create deployment revision: %w", err)
		}
		if err := s.copyDeploymentRelations(ctx, txUow, revision.ID, deployment.ID); err != nil {
			return err
		}

		updated, err = s.refetchDeployment(ctx, txUow, deployment.ID)
		if err != nil {
			return err
		}
		return s.rebuildOrCompensate(ctx, txUow, updated, deployment)
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *Service) CreateOrReplaceFailureResponse(ctx context.Context, cmd CreateOrReplaceFailureResponseCommand) (*deploymentmodel.Deployment, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	var updated *deploymentmodel.Deployment
	err := s.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		deployment, err := s.getDeployment(ctx, txUow, cmd.ID)
		if err != nil {
			return err
		}

		app, err := s.getApp(ctx, txUow, deployment.AppID, apprepo.WithFields("id", "status", "type"))
		if err != nil {
			return err
		}
		if app.Status == appmodel.StatusArchived {
			return serviceerrors.NewConflictError("Cannot update execution limits for archived app.")
		}

		response := &deploymentmodel.FailureResponse{
			DeploymentID: deployment.ID,
			StatusCode:   cmd.StatusCode,
			Headers:      sqltypes.HTTPHeader(cmd.Headers),
			Body:         datatypes.JSON(cmd.Body),
		}
		if err := response.Validate(); err != nil {
			return serviceerrors.NewValidationError("Invalid failure response data.", err)
		}

		if err := txUow.Deployments().UpsertFailureResponse(ctx, response); err != nil {
			s.logger.Error("failed to create or replace failure response", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("create or replace failure response: %w", err)
		}

		revision := revisionmodel.FromDeployment(deployment, revisionmodel.ActionUpdated, nil)
		if err := txUow.DeploymentRevisions().Create(ctx, revision); err != nil {
			s.logger.Error("failed to create deployment revision", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("create deployment revision: %w", err)
		}
		if err := s.copyDeploymentRelations(ctx, txUow, revision.ID, deployment.ID); err != nil {
			return err
		}

		updated, err = s.refetchDeployment(ctx, txUow, deployment.ID)
		if err != nil {
			return err
		}
		return s.rebuildOrCompensate(ctx, txUow, updated, deployment)
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *Service) DeleteExecutionLimits(ctx context.Context, cmd DeleteExecutionLimitsCommand) (*deploymentmodel.Deployment, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	var updated *deploymentmodel.Deployment
	err := s.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		deployment, err := s.getDeployment(ctx, txUow, cmd.ID)
		if err != nil {
			return err
		}

		app, err := s.getApp(ctx, txUow, deployment.AppID, apprepo.WithFields("id", "status", "type"))
		if err != nil {
			return err
		}
		if app.Status == appmodel.StatusArchived {
			return serviceerrors.NewConflictError("Cannot delete execution limits for archived app.")
		}

		if err := txUow.Deployments().DeleteExecutionLimits(ctx, deployment.ID); err != nil {
			s.logger.Error("failed to delete execution limits", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("delete execution limits: %w", err)
		}

		revision := revisionmodel.FromDeployment(deployment, revisionmodel.ActionUpdated, nil)
		if err := txUow.DeploymentRevisions().Create(ctx, revision); err != nil {
			s.logger.Error("failed to create deployment revision", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("create deployment revision: %w", err)
		}
		if err := s.copyDeploymentRelations(ctx, txUow, revision.ID, deployment.ID); err != nil {
			return err
		}

		updated, err = s.refetchDeployment(ctx, txUow, deployment.ID)
		if err != nil {
			return err
		}
		return s.rebuildOrCompensate(ctx, txUow, updated, deployment)
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *Service) DeleteFailureResponse(ctx context.Context, cmd DeleteFailureResponseCommand) (*deploymentmodel.Deployment, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	var updated *deploymentmodel.Deployment
	err := s.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		deployment, err := s.getDeployment(ctx, txUow, cmd.ID)
		if err != nil {
			return err
		}

		app, err := s.getApp(ctx, txUow, deployment.AppID, apprepo.WithFields("id", "status", "type"))
		if err != nil {
			return err
		}
		if app.Status == appmodel.StatusArchived {
			return serviceerrors.NewConflictError("Cannot delete failure response for archived app.")
		}

		if err := txUow.Deployments().DeleteFailureResponse(ctx, deployment.ID); err != nil {
			s.logger.Error("failed to delete failure response", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("delete failure response: %w", err)
		}

		revision := revisionmodel.FromDeployment(deployment, revisionmodel.ActionUpdated, nil)
		if err := txUow.DeploymentRevisions().Create(ctx, revision); err != nil {
			s.logger.Error("failed to create deployment revision", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("create deployment revision: %w", err)
		}
		if err := s.copyDeploymentRelations(ctx, txUow, revision.ID, deployment.ID); err != nil {
			return err
		}

		updated, err = s.refetchDeployment(ctx, txUow, deployment.ID)
		if err != nil {
			return err
		}
		return s.rebuildOrCompensate(ctx, txUow, updated, deployment)
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}
