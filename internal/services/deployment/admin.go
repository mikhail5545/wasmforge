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
	"encoding/json"
	"errors"
	"fmt"

	"github.com/mikhail5545/wasmforge/internal/database"
	apprepo "github.com/mikhail5545/wasmforge/internal/database/app"
	deploymentrepo "github.com/mikhail5545/wasmforge/internal/database/deployment"
	serviceerrors "github.com/mikhail5545/wasmforge/internal/errors"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	deploymentmodel "github.com/mikhail5545/wasmforge/internal/models/deployment"
	revisionmodel "github.com/mikhail5545/wasmforge/internal/models/deployment/revision"
	"go.uber.org/zap"
)

func (s *Service) Get(ctx context.Context, cmd GetCommand) (*deploymentmodel.Deployment, error) {
	if err := cmd.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("", err)
	}

	deployment, err := s.deploymentRepo.Get(ctx, deploymentrepo.WithIDs(cmd.ID), deploymentrepo.WithPreloads(deploymentrepo.PreloadExecutionLimits, deploymentrepo.PreloadFailureResponse))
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
		deploymentrepo.WithExecutionPhases(cmd.ExecutionPhases...),
		deploymentrepo.WithFailurePolicies(cmd.FailurePolicies...),
		deploymentrepo.WithOrder(cmd.OrderField, cmd.OrderDirection),
		deploymentrepo.WithPagination(cmd.PageSize, cmd.PageToken),
		deploymentrepo.WithPreloads(deploymentrepo.PreloadExecutionLimits, deploymentrepo.PreloadFailureResponse),
	}
	if cmd.Enabled != nil {
		opts = append(opts, deploymentrepo.WithEnabled(*cmd.Enabled))
	}
	deployments, nextPageToken, err := s.deploymentRepo.List(ctx, opts...)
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
	err := s.deploymentRepo.Transaction(ctx, func(txRepo deploymentrepo.Repository) error {
		txAppRepo := s.appRepo.WithTx(txRepo)
		txRevisionRepo := s.revisionRepo.WithTx(txRepo)
		txAppVersionRepo := s.appVersionRepo.WithTx(txRepo)

		app, err := s.getApp(ctx, txAppRepo, cmd.AppID)
		if err != nil {
			return err
		}
		if app.Status == appmodel.StatusArchived {
			return serviceerrors.NewConflictError("App is archived and cannot be modified.")
		}

		if cmd.AppVersionID != nil {
			if err := s.checkAppVersion(ctx, txAppVersionRepo, app.ID, *cmd.AppVersionID); err != nil {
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

		if err := txRepo.Create(ctx, deployment); err != nil {
			s.logger.Error("failed to create deployment", zap.Error(err),
				zap.String("app_id", cmd.AppID.String()),
				zap.String("route_id", cmd.RouteID.String()))
			return fmt.Errorf("create deployment: %w", err)
		}

		limits, err := s.createExecutionLimits(ctx, txRepo, cmd.ExecutionLimits, deployment.ID)
		if err != nil {
			return err
		}
		failureResponse, err := s.createFailureResponse(ctx, txRepo, cmd.FailureResponse, deployment.ID)
		if err != nil {
			return err
		}

		revision := revisionmodel.FromDeployment(deployment, revisionmodel.ActionCreated, nil)
		if err := txRevisionRepo.Create(ctx, revision); err != nil {
			s.logger.Error("failed to create deployment revision", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("create deployment revision: %w", err)
		}

		revisionLimits := revisionmodel.ExecutionLimitsFromDeploymentLimits(limits, revision.ID)
		if err := txRevisionRepo.CreateExecutionLimits(ctx, revisionLimits); err != nil {
			s.logger.Error("failed to create deployment revision execution limits", zap.Error(err), zap.String("deployment_id", deployment.ID.String()), zap.String("revision_id", revision.ID.String()))
			return fmt.Errorf("create deployment revision execution limits: %w", err)
		}
		revisionFailureResponse := revisionmodel.FailureResponseFromDeploymentFailureResponse(failureResponse, revision.ID)
		if err := txRevisionRepo.CreateFailureResponse(ctx, revisionFailureResponse); err != nil {
			s.logger.Error("failed to create deployment revision failure response", zap.Error(err), zap.String("deployment_id", deployment.ID.String()), zap.String("revision_id", revision.ID.String()))
			return fmt.Errorf("create deployment revision failure response: %w", err)
		}

		created, err = s.refetchDeployment(ctx, txRepo, deployment.ID)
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
	err := s.deploymentRepo.Transaction(ctx, func(txRepo deploymentrepo.Repository) error {
		txRevisionRepo := s.revisionRepo.WithTx(txRepo)

		deployment, err := s.getDeployment(ctx, txRepo, cmd.ID)
		if err != nil {
			return err
		}
		if deployment.Enabled {
			return serviceerrors.NewConflictError("Deployment must be disabled before updating")
		}

		app, err := s.getApp(ctx, s.appRepo.WithTx(txRepo), deployment.AppID, apprepo.WithFields("id", "status", "type"))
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

		if err := txRepo.Update(ctx, fields, candidate, deployment.ID, deployment.Version); err != nil {
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return serviceerrors.NewConflictError("Deployment has been modified by another process. Please refresh and try again.")
			}
			s.logger.Error("failed to update deployment", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("update deployment: %w", err)
		}

		revision := revisionmodel.FromDeployment(candidate, revisionmodel.ActionUpdated, nil)
		if err := txRevisionRepo.Create(ctx, revision); err != nil {
			s.logger.Error("failed to create deployment revision", zap.Error(err), zap.String("deployment_id", candidate.ID.String()))
			return fmt.Errorf("create deployment revision: %w", err)
		}

		if err := s.copyDeploymentRelations(ctx, txRepo, txRevisionRepo, revision.ID, deployment.ID); err != nil {
			return err
		}

		updated, err = s.refetchDeployment(ctx, txRepo, candidate.ID)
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
	err := s.deploymentRepo.Transaction(ctx, func(txRepo deploymentrepo.Repository) error {
		txAppRepo := s.appRepo.WithTx(txRepo)
		txRevisionRepo := s.revisionRepo.WithTx(txRepo)

		deployment, err := s.getDeployment(ctx, txRepo, cmd.ID)
		if err != nil {
			return err
		}
		if deployment.Enabled {
			return serviceerrors.NewConflictError("Deployment is already enabled.")
		}

		app, err := s.getApp(ctx, txAppRepo, deployment.AppID, apprepo.WithFields("id", "status"))
		if err != nil {
			return err
		}
		if app.Status == appmodel.StatusArchived {
			return serviceerrors.NewConflictError("Cannot enable deployment for archived app.")
		}

		if err := s.checkFailureResponse(ctx, txRepo, deployment); err != nil {
			return err
		}

		if err := txRepo.Enable(ctx, deployment.ID, deployment.Version); err != nil {
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return serviceerrors.NewConflictError("Deployment has been modified by another process. Please refresh and try again.")
			}
			s.logger.Error("failed to enable deployment", zap.Error(err),
				zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("enable deployment: %w", err)
		}

		applied, err = s.refetchDeployment(ctx, txRepo, deployment.ID)
		if err != nil {
			return err
		}

		revision := revisionmodel.FromDeployment(applied, revisionmodel.ActionEnabled, nil)
		if err := txRevisionRepo.Create(ctx, revision); err != nil {
			s.logger.Error("failed to create deployment revision", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("create deployment revision: %w", err)
		}
		if err := s.copyDeploymentRelations(ctx, txRepo, txRevisionRepo, revision.ID, deployment.ID); err != nil {
			return err
		}

		return s.rebuildOrCompensate(ctx, txRepo, txRevisionRepo, applied, deployment)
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
	err := s.deploymentRepo.Transaction(ctx, func(txRepo deploymentrepo.Repository) error {
		txRevisionRepo := s.revisionRepo.WithTx(txRepo)

		deployment, err := s.getDeployment(ctx, txRepo, cmd.ID)
		if err != nil {
			return err
		}
		if !deployment.Enabled {
			return serviceerrors.NewConflictError("Deployment is already disabled.")
		}

		if err := txRepo.Disable(ctx, deployment.ID, deployment.Version); err != nil {
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return serviceerrors.NewConflictError("Deployment has been modified by another process. Please refresh and try again.")
			}
			s.logger.Error("failed to disable deployment", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("failed to disable deployment: %w", err)
		}

		applied, err = s.refetchDeployment(ctx, txRepo, deployment.ID)
		if err != nil {
			return err
		}

		revision := revisionmodel.FromDeployment(applied, revisionmodel.ActionDisabled, nil)
		if err := txRevisionRepo.Create(ctx, revision); err != nil {
			s.logger.Error("failed to create deployment revision", zap.Error(err), zap.String("deployment_id", applied.ID.String()))
			return fmt.Errorf("create deployment revision: %w", err)
		}
		if err := s.copyDeploymentRelations(ctx, txRepo, txRevisionRepo, revision.ID, applied.ID); err != nil {
			return err
		}

		return s.rebuildOrCompensate(ctx, txRepo, txRevisionRepo, applied, deployment)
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

	return s.deploymentRepo.Transaction(ctx, func(txRepo deploymentrepo.Repository) error {
		txRevisionRepo := s.revisionRepo.WithTx(txRepo)

		deployment, err := s.getDeployment(ctx, txRepo, cmd.ID)
		if err != nil {
			return err
		}
		if deployment.Enabled {
			return serviceerrors.NewConflictError("Enabled deployments must be disabled before deletion")
		}

		revision := revisionmodel.FromDeployment(deployment, revisionmodel.ActionDeleted, nil)
		if err := txRevisionRepo.Create(ctx, revision); err != nil {
			s.logger.Error("failed to create deployment revision", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("create deployment revision: %w", err)
		}
		if err := s.copyDeploymentRelations(ctx, txRepo, txRevisionRepo, revision.ID, deployment.ID); err != nil {
			return err
		}

		if err := txRepo.Delete(ctx, deployment.ID, deployment.Version); err != nil {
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
	err := s.deploymentRepo.Transaction(ctx, func(txRepo deploymentrepo.Repository) error {
		txRevisionRepo := s.revisionRepo.WithTx(txRepo)
		txAppRepo := s.appRepo.WithTx(txRepo)
		txAppVersionRepo := s.appVersionRepo.WithTx(txRepo)

		deployment, err := s.getDeployment(ctx, txRepo, cmd.ID)
		if err != nil {
			return err
		}

		revision, err := s.getRevision(ctx, txRevisionRepo, cmd.RevisionID)
		if err != nil {
			return err
		}
		if revision.DeploymentID != deployment.ID {
			return serviceerrors.NewValidationError("Revision does not belong to the specified deployment.", nil)
		}

		app, err := s.getApp(ctx, txAppRepo, deployment.AppID, apprepo.WithFields("id", "status", "type"))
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
			if err := s.checkAppVersion(ctx, txAppVersionRepo, app.ID, *rollback.AppVersionID); err != nil {
				return err
			}
		}

		fields := diffDeployment(deployment.Snapshot(), rollback.Snapshot())
		if err := txRepo.Update(ctx, fields, rollback, deployment.ID, deployment.Version); err != nil {
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return serviceerrors.NewConflictError("Deployment has been modified by another process. Please refresh and try again.")
			}
			s.logger.Error("failed to rollback deployment", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("failed to rollback deployment: %w", err)
		}

		if err := s.rollbackRelations(ctx, txRepo, txRevisionRepo, deployment.ID, revision.ID); err != nil {
			return err
		}

		newRevision := revisionmodel.FromDeployment(rollback, revisionmodel.ActionRolledBack, &revision.ID)
		if err := txRevisionRepo.Create(ctx, newRevision); err != nil {
			s.logger.Error("failed to create deployment revision", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("create deployment revision: %w", err)
		}
		if err := s.copyDeploymentRelations(ctx, txRepo, txRevisionRepo, newRevision.ID, deployment.ID); err != nil {
			return err
		}

		applied, err = s.refetchDeployment(ctx, txRepo, deployment.ID)
		if err != nil {
			return err
		}
		return s.rebuildOrCompensate(ctx, txRepo, txRevisionRepo, applied, deployment)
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
	err := s.deploymentRepo.Transaction(ctx, func(txRepo deploymentrepo.Repository) error {
		txAppRepo := s.appRepo.WithTx(txRepo)
		txRevisionRepo := s.revisionRepo.WithTx(txRepo)

		deployment, err := s.getDeployment(ctx, txRepo, cmd.ID)
		if err != nil {
			return err
		}

		app, err := s.getApp(ctx, txAppRepo, deployment.AppID, apprepo.WithFields("id", "status", "type"))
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

		if err := txRepo.UpsertExecutionLimits(ctx, limits); err != nil {
			s.logger.Error("failed to create or replace execution limits", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("create or replace execution limits: %w", err)
		}

		revision := revisionmodel.FromDeployment(deployment, revisionmodel.ActionUpdated, nil)
		if err := txRevisionRepo.Create(ctx, revision); err != nil {
			s.logger.Error("failed to create deployment revision", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("create deployment revision: %w", err)
		}
		if err := s.copyDeploymentRelations(ctx, txRepo, txRevisionRepo, revision.ID, deployment.ID); err != nil {
			return err
		}

		updated, err = s.refetchDeployment(ctx, txRepo, deployment.ID)
		if err != nil {
			return err
		}
		return s.rebuildOrCompensate(ctx, txRepo, txRevisionRepo, updated, deployment)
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
	err := s.deploymentRepo.Transaction(ctx, func(txRepo deploymentrepo.Repository) error {
		txAppRepo := s.appRepo.WithTx(txRepo)
		txRevisionRepo := s.revisionRepo.WithTx(txRepo)

		deployment, err := s.getDeployment(ctx, txRepo, cmd.ID)
		if err != nil {
			return err
		}

		app, err := s.getApp(ctx, txAppRepo, deployment.AppID, apprepo.WithFields("id", "status", "type"))
		if err != nil {
			return err
		}
		if app.Status == appmodel.StatusArchived {
			return serviceerrors.NewConflictError("Cannot update execution limits for archived app.")
		}

		headersJson, err := json.Marshal(cmd.Headers)
		if err != nil {
			s.logger.Error("failed to marshal headers", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("marshal headers: %w", err)
		}
		response := &deploymentmodel.FailureResponse{
			DeploymentID: deployment.ID,
			StatusCode:   cmd.StatusCode,
			Headers:      headersJson,
			Body:         cmd.Body,
		}
		if err := response.Validate(); err != nil {
			return serviceerrors.NewValidationError("Invalid failure response data.", err)
		}

		if err := txRepo.UpsertFailureResponse(ctx, response); err != nil {
			s.logger.Error("failed to create or replace failure response", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("create or replace failure response: %w", err)
		}

		revision := revisionmodel.FromDeployment(deployment, revisionmodel.ActionUpdated, nil)
		if err := txRevisionRepo.Create(ctx, revision); err != nil {
			s.logger.Error("failed to create deployment revision", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
			return fmt.Errorf("create deployment revision: %w", err)
		}
		if err := s.copyDeploymentRelations(ctx, txRepo, txRevisionRepo, revision.ID, deployment.ID); err != nil {
			return err
		}

		updated, err = s.refetchDeployment(ctx, txRepo, deployment.ID)
		if err != nil {
			return err
		}
		return s.rebuildOrCompensate(ctx, txRepo, txRevisionRepo, updated, deployment)
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}
