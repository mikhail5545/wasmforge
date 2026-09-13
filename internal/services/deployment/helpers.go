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

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	apprepo "github.com/mikhail5545/wasmforge/internal/database/app"
	versionrepo "github.com/mikhail5545/wasmforge/internal/database/app/version"
	deploymentrepo "github.com/mikhail5545/wasmforge/internal/database/deployment"
	revisionrepo "github.com/mikhail5545/wasmforge/internal/database/deployment/revision"
	"github.com/mikhail5545/wasmforge/internal/database/sqltypes"
	serviceerrors "github.com/mikhail5545/wasmforge/internal/errors"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	deploymentmodel "github.com/mikhail5545/wasmforge/internal/models/deployment"
	revisionmodel "github.com/mikhail5545/wasmforge/internal/models/deployment/revision"
	"go.uber.org/zap"
	"gorm.io/datatypes"
)

func (s *Service) getDeployment(ctx context.Context, txRepo deploymentrepo.Repository, id uuid.UUID) (*deploymentmodel.Deployment, error) {
	deployment, err := txRepo.Get(ctx, deploymentrepo.WithIDs(id))
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, serviceerrors.NewNotFoundError("Deployment not found.")
		}
		s.logger.Error("failed to get deployment", zap.Error(err), zap.String("deployment_id", id.String()))
		return nil, fmt.Errorf("failed to get deployment: %w", err)
	}
	return deployment, nil
}

func (s *Service) getApp(ctx context.Context, txRepo apprepo.Repository, id uuid.UUID, opt ...apprepo.FilterOption) (*appmodel.App, error) {
	app, err := txRepo.Get(ctx, append(opt, apprepo.WithIDs(id), apprepo.WithStatuses(appmodel.StatusActive, appmodel.StatusArchived))...)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, serviceerrors.NewNotFoundError("App not found.")
		}
		s.logger.Error("failed to get app", zap.String("app_id", id.String()), zap.Error(err))
		return nil, fmt.Errorf("failed to get app: %w", err)
	}
	return app, nil
}

func (s *Service) getRevision(ctx context.Context, txRepo revisionrepo.Repository, id uuid.UUID) (*revisionmodel.DeploymentRevision, error) {
	revision, err := txRepo.Get(ctx, revisionrepo.WithIDs(id))
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, serviceerrors.NewNotFoundError("Deployment revision not found.")
		}
		s.logger.Error("failed to get deployment revision", zap.Error(err), zap.String("revision_id", id.String()))
		return nil, fmt.Errorf("failed to get deployment revision: %w", err)
	}
	return revision, nil
}

func (s *Service) checkAppVersion(ctx context.Context, txAppVersionRepo versionrepo.Repository, appID, versionID uuid.UUID) error {
	version, err := txAppVersionRepo.Get(ctx, versionrepo.WithIDs(versionID))
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return serviceerrors.NewNotFoundError("App version not found.")
		}
		s.logger.Error("failed to get app version", zap.Error(err), zap.String("app_version_id", versionID.String()))
		return fmt.Errorf("failed to get app version: %w", err)
	}
	if version.AppID != appID {
		return serviceerrors.NewConflictError("App version does not belong to the specified app.")
	}
	return nil
}

func (s *Service) refetchDeployment(ctx context.Context, txRepo deploymentrepo.Repository, id uuid.UUID) (*deploymentmodel.Deployment, error) {
	deployment, err := txRepo.Get(ctx, deploymentrepo.WithIDs(id), deploymentrepo.WithPreloads(deploymentrepo.PreloadExecutionLimits, deploymentrepo.PreloadFailureResponse))
	if err != nil {
		s.logger.Error("failed to refetch deployment", zap.Error(err), zap.String("deployment_id", id.String()))
		return nil, fmt.Errorf("refetch deployment: %w", err)
	}
	return deployment, nil
}

func buildDeployment(cmd CreateCommand) (*deploymentmodel.Deployment, error) {
	deployment := &deploymentmodel.Deployment{
		AppID:                cmd.AppID,
		RouteID:              cmd.RouteID,
		AppVersionID:         cmd.AppVersionID,
		AppVersionConstraint: cmd.AppVersionConstraint,
		ExecutionPhase:       cmd.ExecutionPhase,
		Order:                cmd.Order,
		FailurePolicy:        cmd.FailurePolicy,
		Enabled:              false,
	}
	return deployment, nil
}

func buildExecutionLimits(cmd *CreateCommandExecutionLimits, deploymentID uuid.UUID) *deploymentmodel.ExecutionLimits {
	if cmd == nil {
		return nil
	}

	return &deploymentmodel.ExecutionLimits{
		DeploymentID:         deploymentID,
		MaxMemoryBytes:       cmd.MaxMemoryBytes,
		TimeoutMS:            cmd.TimeoutMS,
		Fuel:                 cmd.Fuel,
		MaxRequestBodyBytes:  cmd.MaxRequestBodyBytes,
		MaxResponseBodyBytes: cmd.MaxResponseBodyBytes,
		MaxHostCalls:         cmd.MaxHostCalls,
		MaxConcurrency:       cmd.MaxConcurrency,
	}
}

func buildFailureResponse(cmd *CreateCommandFailureResponse, deploymentID uuid.UUID) (*deploymentmodel.FailureResponse, error) {
	if cmd == nil {
		return nil, nil
	}

	statusCode, headers, body := failureResponseFields(cmd.StatusCode, cmd.Headers, cmd.Body)
	return &deploymentmodel.FailureResponse{
		DeploymentID: deploymentID,
		StatusCode:   statusCode,
		Headers:      headers,
		Body:         body,
	}, nil
}

func failureResponseFields(statusCode *int, headers *deploymentmodel.FailureResponseHeaders, body *string) (int, sqltypes.HTTPHeader, datatypes.JSON) {
	status := 0
	if statusCode != nil {
		status = *statusCode
	}
	resultHeaders := sqltypes.HTTPHeader{}
	if headers != nil {
		resultHeaders = sqltypes.HTTPHeader(headers.Headers)
	}
	resultBody := datatypes.JSON(nil)
	if body != nil {
		resultBody = datatypes.JSON(*body)
	}
	return status, resultHeaders, resultBody
}

func (s *Service) createFailureResponse(ctx context.Context, txRepo deploymentrepo.Repository, cmd *CreateCommandFailureResponse, deploymentID uuid.UUID) (*deploymentmodel.FailureResponse, error) {
	if cmd == nil {
		return nil, nil
	}

	failureResponse, err := buildFailureResponse(cmd, deploymentID)
	if err != nil {
		s.logger.Error("failed to build failure response", zap.Error(err), zap.String("deployment_id", deploymentID.String()))
		return nil, fmt.Errorf("build failure response: %w", err)
	}
	if err := failureResponse.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("Invalid failure response data.", "failure_response")
	}
	if err := txRepo.CreateFailureResponse(ctx, failureResponse); err != nil {
		s.logger.Error("failed to create failure response", zap.Error(err), zap.String("deployment_id", deploymentID.String()))
		return nil, fmt.Errorf("create failure response: %w", err)
	}
	return failureResponse, nil
}

func (s *Service) createExecutionLimits(ctx context.Context, txRepo deploymentrepo.Repository, cmd *CreateCommandExecutionLimits, deploymentID uuid.UUID) (*deploymentmodel.ExecutionLimits, error) {
	if cmd == nil {
		return nil, nil
	}

	executionLimits := buildExecutionLimits(cmd, deploymentID)
	if err := executionLimits.Validate(); err != nil {
		return nil, serviceerrors.NewValidationError("Invalid execution limits data.", "execution_limits")
	}
	if err := txRepo.CreateExecutionLimits(ctx, executionLimits); err != nil {
		s.logger.Error("failed to create execution limits", zap.Error(err), zap.String("deployment_id", deploymentID.String()))
		return nil, fmt.Errorf("create execution limits: %w", err)
	}
	return executionLimits, nil
}

func (s *Service) rebuildOrCompensate(ctx context.Context, txRepo deploymentrepo.Repository, txRevisionRepo revisionrepo.Repository, applied, previous *deploymentmodel.Deployment) error {
	if s.rebuilder == nil {
		return nil
	}
	if err := s.rebuilder.RebuildRoute(ctx, applied.RouteID); err != nil {
		if err := txRepo.Update(ctx, diffDeployment(applied.Snapshot(), previous.Snapshot()), previous, previous.ID, previous.Version); err != nil {
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return serviceerrors.NewConflictError("Failed to rollback deployment after rebuild failure due to concurrent modification.")
			}
			s.logger.Error("failed to rollback deployment after rebuild failure", zap.Error(err), zap.String("deployment_id", previous.ID.String()))
			return fmt.Errorf("failed to rollback deployment after rebuild failure: %w", err)
		}
		revision := revisionmodel.FromDeployment(previous, revisionmodel.ActionRebuildCompensated, nil)
		if err := txRevisionRepo.Create(ctx, revision); err != nil {
			s.logger.Error("failed to append rollback revision after rebuild failure", zap.Error(err), zap.String("deployment_id", previous.ID.String()))
			return fmt.Errorf("failed to create rollback revision after rebuild failure: %w", err)
		}
		if err := s.copyDeploymentRelations(ctx, txRepo, txRevisionRepo, revision.ID, previous.ID); err != nil {
			return err
		}
		return fmt.Errorf("failed to rebuild route: %w", err)
	}
	return nil
}

func (s *Service) checkFailureResponse(ctx context.Context, txRepo deploymentrepo.Repository, deployment *deploymentmodel.Deployment) error {
	if deployment.FailurePolicy != deploymentmodel.FailurePolicyReturnResponse {
		return nil
	}

	failureResponse, err := txRepo.GetFailureResponse(ctx, deployment.ID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return serviceerrors.NewConflictError("Deployment with failure policy 'return_response' must have a failure response defined.")
		}
		s.logger.Error("failed to get failure response", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
		return fmt.Errorf("get failure response: %w", err)
	}
	if err := failureResponse.Validate(); err != nil {
		return serviceerrors.NewValidationError("Invalid failure response for deployment.", err)
	}
	return nil
}

func (s *Service) copyDeploymentRelations(ctx context.Context, txRepo deploymentrepo.Repository, txRevisionRepo revisionrepo.Repository, revisionID, deploymentID uuid.UUID) error {
	if err := s.copyExecutionLimits(ctx, txRepo, txRevisionRepo, revisionID, deploymentID); err != nil {
		s.logger.Error("failed to copy execution limits to revision", zap.Error(err),
			zap.String("deployment_id", deploymentID.String()),
			zap.String("revision_id", revisionID.String()))
		return fmt.Errorf("copy execution limits to revision: %w", err)
	}
	if err := s.copyFailureResponse(ctx, txRepo, txRevisionRepo, revisionID, deploymentID); err != nil {
		s.logger.Error("failed to copy failure response to revision", zap.Error(err),
			zap.String("deployment_id", deploymentID.String()),
			zap.String("revision_id", revisionID.String()))
		return fmt.Errorf("copy failure response to revision: %w", err)
	}
	return nil
}

func (s *Service) copyExecutionLimits(ctx context.Context, txRepo deploymentrepo.Repository, txRevisionRepo revisionrepo.Repository, revisionID, deploymentID uuid.UUID) error {
	executionLimits, err := txRepo.GetExecutionLimits(ctx, deploymentID)
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		s.logger.Error("failed to get execution limits", zap.Error(err), zap.String("deployment_id", deploymentID.String()))
		return fmt.Errorf("get execution limits: %w", err)
	}
	if executionLimits == nil {
		return nil
	}

	revisionExecutionLimits := revisionmodel.ExecutionLimitsFromDeploymentLimits(executionLimits, revisionID)
	if err := txRevisionRepo.CreateExecutionLimits(ctx, revisionExecutionLimits); err != nil {
		s.logger.Error("failed to create execution limits for revision", zap.Error(err), zap.String("revision_id", revisionID.String()))
		return fmt.Errorf("create execution limits for revision: %w", err)
	}
	return nil
}

func (s *Service) copyFailureResponse(ctx context.Context, txRepo deploymentrepo.Repository, txRevisionRepo revisionrepo.Repository, revisionID, deploymentID uuid.UUID) error {
	failureResponse, err := txRepo.GetFailureResponse(ctx, deploymentID)
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		s.logger.Error("failed to get failure response", zap.Error(err), zap.String("deployment_id", deploymentID.String()))
		return fmt.Errorf("get failure response: %w", err)
	}
	if failureResponse == nil {
		return nil
	}

	revisionFailureResponse := revisionmodel.FailureResponseFromDeploymentFailureResponse(failureResponse, revisionID)
	if err := txRevisionRepo.CreateFailureResponse(ctx, revisionFailureResponse); err != nil {
		s.logger.Error("failed to create failure response for revision", zap.Error(err), zap.String("revision_id", revisionID.String()))
		return fmt.Errorf("create failure response for revision: %w", err)
	}

	return nil
}

func (s *Service) rollbackRelations(ctx context.Context, txRepo deploymentrepo.Repository, txRevisionRepo revisionrepo.Repository, deploymentID, revisionID uuid.UUID) error {
	if err := s.rollbackExecutionLimits(ctx, txRepo, txRevisionRepo, deploymentID, revisionID); err != nil {
		return err
	}
	if err := s.rollbackFailureResponse(ctx, txRepo, txRevisionRepo, deploymentID, revisionID); err != nil {
		return err
	}
	return nil
}

func (s *Service) rollbackExecutionLimits(ctx context.Context, txRepo deploymentrepo.Repository, txRevisionRepo revisionrepo.Repository, deploymentID, revisionID uuid.UUID) error {
	revisionExecutionLimits, err := txRevisionRepo.GetExecutionLimits(ctx, revisionID)
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		s.logger.Error("failed to get execution limits", zap.Error(err), zap.String("revision_id", revisionID.String()))
		return fmt.Errorf("get execution limits: %w", err)
	}

	if err := txRepo.DeleteExecutionLimits(ctx, deploymentID); err != nil {
		s.logger.Error("failed to delete execution limits for deployment", zap.Error(err), zap.String("deployment_id", deploymentID.String()))
		return fmt.Errorf("failed to delete execution limits for deployment: %w", err)
	}

	if revisionExecutionLimits == nil {
		return nil
	}

	rolledBack := revisionExecutionLimits.Apply()
	if err := txRepo.CreateExecutionLimits(ctx, rolledBack); err != nil {
		s.logger.Error("failed to create execution limits for deployment", zap.Error(err), zap.String("deployment_id", deploymentID.String()))
		return fmt.Errorf("failed to create execution limits for deployment: %w", err)
	}
	return nil
}

func (s *Service) rollbackFailureResponse(ctx context.Context, txRepo deploymentrepo.Repository, txRevisionRepo revisionrepo.Repository, deploymentID, revisionID uuid.UUID) error {
	revisionFailureResponse, err := txRevisionRepo.GetFailureResponse(ctx, revisionID)
	if err != nil && !errors.Is(err, database.ErrNotFound) {
		s.logger.Error("failed to get failure response", zap.Error(err), zap.String("revision_id", revisionID.String()))
		return fmt.Errorf("failed to get failure response: %w", err)
	}

	if err := txRepo.DeleteFailureResponse(ctx, deploymentID); err != nil {
		s.logger.Error("failed to delete failure response for deployment", zap.Error(err), zap.String("deployment_id", deploymentID.String()))
		return fmt.Errorf("failed to delete failure response for deployment: %w", err)
	}

	if revisionFailureResponse == nil {
		return nil
	}

	rolledBack := revisionFailureResponse.Apply()
	if err := txRepo.CreateFailureResponse(ctx, rolledBack); err != nil {
		s.logger.Error("failed to create failure response for deployment", zap.Error(err), zap.String("deployment_id", deploymentID.String()))
		return fmt.Errorf("failed to create failure response for deployment: %w", err)
	}
	return nil
}

func applyPatch(deployment *deploymentmodel.Deployment, cmd UpdateCommand) (*deploymentmodel.Deployment, []string, error) {
	before := deployment.Snapshot()
	candidate := *deployment

	if cmd.AppVersionConstraint.Set {
		if cmd.AppVersionConstraint.Value == nil {
			return nil, nil, errors.New("app version constraint cannot be nil")
		}
		candidate.AppVersionConstraint = *cmd.AppVersionConstraint.Value
	}
	if cmd.ExecutionPhase.Set {
		if cmd.ExecutionPhase.Value == nil {
			return nil, nil, errors.New("execution phase cannot be nil")
		}
		candidate.ExecutionPhase = *cmd.ExecutionPhase.Value
	}
	if cmd.Order.Set {
		if cmd.Order.Value == nil {
			return nil, nil, errors.New("order cannot be nil")
		}
		candidate.Order = *cmd.Order.Value
	}
	if cmd.FailurePolicy.Set {
		if cmd.FailurePolicy.Value == nil {
			return nil, nil, errors.New("failure policy cannot be nil")
		}
		candidate.FailurePolicy = *cmd.FailurePolicy.Value
	}
	if cmd.Config.Set {
		if cmd.Config.Value == nil {
			candidate.Config = nil
		}
		candidate.Config = datatypes.JSON(*cmd.Config.Value)
	}
	return &candidate, diffDeployment(before, candidate.Snapshot()), nil
}

func diffDeployment(before, after deploymentmodel.Snapshot) []string {
	fields := make([]string, 0)
	if before.AppVersionConstraint != after.AppVersionConstraint {
		fields = append(fields, "app_version_constraint")
	}
	if before.ExecutionPhase != after.ExecutionPhase {
		fields = append(fields, "execution_phase")
	}
	if before.Order != after.Order {
		fields = append(fields, "order")
	}
	if before.FailurePolicy != after.FailurePolicy {
		fields = append(fields, "failure_policy")
	}
	if before.Enabled != after.Enabled {
		fields = append(fields, "enabled")
	}
	if before.Config == nil && after.Config != nil || before.Config != nil && after.Config == nil {
		fields = append(fields, "config")
	}
	return fields
}
