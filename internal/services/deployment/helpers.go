/*
 * Copyright (c) 2026. Mikhail Kulik
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU Affero General Public License as published
 * by the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU Affero General Public License for more details.
 *
 * You should have received a copy of the GNU Affero General Public License
 * along with this program.  If not, see <https://www.gnu.org/licenses/>.
 */

package deployment

import (
	"context"
	"errors"
	"fmt"

	"github.com/Masterminds/semver/v3"
	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	apprepo "github.com/mikhail5545/wasmforge/internal/database/app"
	versionrepo "github.com/mikhail5545/wasmforge/internal/database/app/version"
	deploymentrepo "github.com/mikhail5545/wasmforge/internal/database/deployment"
	artifactrepo "github.com/mikhail5545/wasmforge/internal/database/storage/artifact"
	serviceerrors "github.com/mikhail5545/wasmforge/internal/errors"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	versionmodel "github.com/mikhail5545/wasmforge/internal/models/app/version"
	deploymentmodel "github.com/mikhail5545/wasmforge/internal/models/deployment"
	revisionmodel "github.com/mikhail5545/wasmforge/internal/models/deployment/revision"
	artifactmodel "github.com/mikhail5545/wasmforge/internal/models/storage/artifact"
	storagecore "github.com/mikhail5545/wasmforge/internal/storage/core"
	"github.com/mikhail5545/wasmforge/internal/util/patch"
	"go.uber.org/zap"
)

func (s *Service) lockDeployment(ctx context.Context, txRepo deploymentrepo.Repository, id uuid.UUID) (*deploymentmodel.Deployment, error) {
	deployment, err := txRepo.LockForUpdate(ctx, id)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, serviceerrors.NewNotFoundError("Deployment not found.")
		}
		s.logger.Error("failed to lock deployment for update", zap.Error(err), zap.String("deployment_id", id.String()))
		return nil, fmt.Errorf("lock deployment for update: %w", err)
	}
	return deployment, nil
}

func (s *Service) refetchDeployment(ctx context.Context, txRepo deploymentrepo.Repository, id uuid.UUID) (*deploymentmodel.Deployment, error) {
	deployment, err := txRepo.Get(ctx, deploymentrepo.WithIDs(id))
	if err != nil {
		s.logger.Error("failed to refetch deployment", zap.Error(err), zap.String("deployment_id", id.String()))
		return nil, fmt.Errorf("refetch deployment: %w", err)
	}
	return deployment, nil
}

func (s *Service) appendRevision(ctx context.Context,
	txRepo deploymentrepo.Repository,
	deployment *deploymentmodel.Deployment,
	action revisionmodel.Action,
	source *uint64,
) error {
	snapshot, err := deployment.EncodeSnapshot()
	if err != nil {
		s.logger.Error("failed to encode deployment snapshot", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
		return fmt.Errorf("encode deployment snapshot: %w", err)
	}
	revision := revisionmodel.DeploymentRevision{
		DeploymentID: deployment.ID, Action: action, Snapshot: snapshot, SourceNumber: source,
	}
	if err := txRepo.AppendRevision(ctx, &revision); err != nil {
		s.logger.Error("failed to append deployment revision", zap.Error(err), zap.String("deployment_id", deployment.ID.String()))
		return fmt.Errorf("append deployment revision: %w", err)
	}
	deployment.Revision = revision.Number
	return nil
}

func (s *Service) rebuildOrCompensate(ctx context.Context, txRepo deploymentrepo.Repository, applied, previous *deploymentmodel.Deployment) error {
	if s.rebuilder == nil {
		return nil
	}
	if err := s.rebuilder.RebuildRoute(ctx, applied.RouteID); err != nil {
		if err := txRepo.Update(ctx, previous); err != nil {
			return fmt.Errorf("rollback deployment after rebuild failure: %w", err)
		}
		if err := s.appendRevision(ctx, txRepo, previous, revisionmodel.ActionRebuildCompensated, nil); err != nil {
			return fmt.Errorf("append rollback revision after rebuild failure: %w", err)
		}
		return fmt.Errorf("rebuild route: %w", err)
	}
	return nil
}

func (s *Service) refetch(ctx context.Context, txRepo deploymentrepo.Repository, bestEffort *deploymentmodel.Deployment) *deploymentmodel.Deployment {
	if bestEffort == nil {
		return nil
	}
	deployment, err := txRepo.Get(ctx, deploymentrepo.WithIDs(bestEffort.ID))
	if err != nil {
		s.logger.Error("failed to refetch deployment", zap.Error(err), zap.String("deployment_id", bestEffort.ID.String()))
		return bestEffort
	}
	return deployment
}

func buildUpdates(deployment *deploymentmodel.Deployment, req *deploymentmodel.UpdateRequest) map[string]any {
	updates := make(map[string]any)

	patch.UpdateIfChanged(updates, "app_version_constraint", &deployment.AppVersionConstraint, req.AppVersionConstraint)
	patch.UpdateIfChanged(updates, "execution_phase", &deployment.ExecutionPhase, req.ExecutionPhase)
	patch.UpdateIfChanged(updates, "order", &deployment.Order, req.Order)
	patch.UpdateIfChanged(updates, "failure_policy", &deployment.FailurePolicy, req.FailurePolicy)

	if req.Limits != nil {
		updates["limits"] = *req.Limits
	}
	if req.FailureResponse != nil {
		updates["failure_response"] = *req.FailureResponse
	}
	if req.Config != nil {
		updates["config"] = req.Config
	}
	return updates
}

type ResolvedDeployment struct {
	Deployment *deploymentmodel.Deployment
	App        *appmodel.App
	Version    *versionmodel.AppVersion
	Artifact   *artifactmodel.Artifact
	ObjectRef  storagecore.ObjectRef
}

func (s *Service) listResolvedByRoute(ctx context.Context, routeID uuid.UUID) ([]ResolvedDeployment, error) {
	deployments, err := s.deploymentRepo.UnpaginatedList(ctx,
		deploymentrepo.WithRouteIDs(routeID),
		deploymentrepo.WithEnabled(true),
		deploymentrepo.WithOrderBy("execution_phase ASC, `order` ASC"))
	if err != nil {
		s.logger.Error("failed to list deployments by route", zap.Error(err), zap.String("route_id", routeID.String()))
		return nil, fmt.Errorf("list deployments by route: %w", err)
	}
	if len(deployments) == 0 {
		return []ResolvedDeployment{}, nil
	}

	resolved := make([]ResolvedDeployment, 0, len(deployments))
	for i, d := range deployments {
		resolved[i].Deployment = d
	}

	appIDs := make(uuid.UUIDs, len(deployments))
	for i, d := range deployments {
		appIDs[i] = d.AppID
	}
	mappedApps, err := s.getMappedApps(ctx, appIDs)
	if err != nil {
		return nil, err
	}
	if len(mappedApps) == 0 {
		return []ResolvedDeployment{}, nil
	}

	versionIDs := make(uuid.UUIDs, 0, len(deployments))
	for _, d := range deployments {
		if d.AppVersionID != nil {
			versionIDs = append(versionIDs, *d.AppVersionID)
		}
	}

	mappedVersions, err := s.getMappedVersions(ctx, versionIDs)
	if err != nil {
		return nil, err
	}
	if len(mappedVersions) == 0 {
		return []ResolvedDeployment{}, nil
	}

	unresolvedAppIDs := make(uuid.UUIDs, 0, len(deployments))
	for i := range resolved {
		r := &resolved[i]

		app, ok := mappedApps[r.Deployment.AppID]
		if !ok {
			return nil, serviceerrors.NewNotFoundError(fmt.Sprintf(
				"app %s not found for deployment %s",
				r.Deployment.AppID, r.Deployment.ID,
			))
		}
		r.App = app

		if r.Deployment.AppVersionID != nil {
			version, ok := mappedVersions[*r.Deployment.AppVersionID]
			if !ok {
				return nil, serviceerrors.NewNotFoundError(fmt.Sprintf(
					"app version %s not found for deployment %s",
					*r.Deployment.AppVersionID, r.Deployment.ID,
				))
			}
			r.Version = version
		} else {
			unresolvedAppIDs = append(unresolvedAppIDs, r.Deployment.AppID)
		}
	}

	unresolvedVersions, err := s.appVersionRepo.UnpaginatedList(ctx, versionrepo.WithAppIDs(unresolvedAppIDs...))
	if err != nil {
		s.logger.Error("failed to list all app versions by app IDs", zap.Error(err))
		return nil, fmt.Errorf("list all app versions by app IDs: %w", err)
	}
	mappedUnresolvedVersions := make(map[uuid.UUID][]*versionmodel.AppVersion, len(unresolvedVersions))
	for _, v := range unresolvedVersions {
		mappedUnresolvedVersions[v.AppID] = append(mappedUnresolvedVersions[v.AppID], v)
	}

	for i := range resolved {
		r := &resolved[i]

		if r.Version != nil {
			continue
		}

		version, err := s.resolveVersion(r.Deployment, mappedUnresolvedVersions[r.App.ID])
		if err != nil {
			s.logger.Error("failed to resolve version for deployment", zap.Error(err), zap.String("deployment_id", r.Deployment.ID.String()))
			return nil, fmt.Errorf("resolve version for deployment %s: %w", r.Deployment.ID, err)
		}
		r.Version = version
	}

	artifactIDs := make(uuid.UUIDs, 0, len(resolved))
	for _, r := range resolved {
		if r.Version != nil {
			artifactIDs = append(artifactIDs, r.Version.ArtifactID)
		}
	}

	mappedArtifacts, err := s.getMappedArtifacts(ctx, artifactIDs)
	if err != nil {
		return nil, err
	}
	if len(mappedArtifacts) == 0 {
		return []ResolvedDeployment{}, nil
	}

	for i := range resolved {
		r := &resolved[i]

		if r.Version == nil {
			continue
		}

		artifact, ok := mappedArtifacts[r.Version.ArtifactID]
		if !ok {
			s.logger.Error("artifact not found for version",
				zap.String("version_id", r.Version.ID.String()),
				zap.String("artifact_id", r.Version.ArtifactID.String()))
			return nil, serviceerrors.NewNotFoundError(fmt.Sprintf(
				"artifact %s not found for version %s",
				r.Version.ArtifactID, r.Version.ID,
			))
		}
		if artifact.AppID != nil && *artifact.AppID != r.Deployment.AppID {
			return nil, fmt.Errorf("artifact %s belongs to a different app than deployment %s", artifact.ID, r.Deployment.ID)
		}
		objRef := storagecore.ObjectRef{
			Bucket: storagecore.BucketType(artifact.ObjectRefBucket),
			Key:    artifact.ObjectRefKey,
		}
		if objRef.Bucket == "" || objRef.Key == "" {
			return nil, fmt.Errorf("artifact %s object reference is incomplete", artifact.ID)
		}

		if r.Version != nil {
			r.Artifact = artifact
			r.ObjectRef = objRef
		}
	}

	return resolved, nil
}

func (s *Service) resolveVersion(
	deployment *deploymentmodel.Deployment,
	versions []*versionmodel.AppVersion,
) (*versionmodel.AppVersion, error) {
	constraint, err := semver.NewConstraint(deployment.AppVersionConstraint)
	if err != nil {
		s.logger.Error("failed to parse version constraint",
			zap.Error(err),
			zap.String("deployment_id", deployment.ID.String()),
			zap.String("constraint", deployment.AppVersionConstraint))
		return nil, serviceerrors.NewValidationError("invalid version constraint", "app_version_constraint")
	}

	var best *versionmodel.AppVersion
	var bestVersion *semver.Version

	for _, version := range versions {
		parsed, err := semver.NewVersion(version.Version)
		if err != nil || !constraint.Check(parsed) {
			continue
		}

		if bestVersion == nil || parsed.GreaterThan(bestVersion) {
			best = version
			bestVersion = parsed
		}
	}

	if best == nil {
		return nil, serviceerrors.NewNotFoundError(fmt.Sprintf("no app version matches constraint %q", deployment.AppVersionConstraint))
	}

	return best, nil
}

func (s *Service) getMappedApps(ctx context.Context, appIDs []uuid.UUID) (map[uuid.UUID]*appmodel.App, error) {
	apps, err := s.appRepo.UnpaginatedList(ctx, apprepo.WithIDs(appIDs...), apprepo.WithStatuses(appmodel.StatusActive))
	if err != nil {
		s.logger.Error("failed to list apps by IDs", zap.Error(err))
		return nil, fmt.Errorf("list apps by IDs: %w", err)
	}
	mappedApps := make(map[uuid.UUID]*appmodel.App, len(apps))
	for _, a := range apps {
		mappedApps[a.ID] = a
	}
	return mappedApps, nil
}

func (s *Service) getMappedVersions(ctx context.Context, versionIDs []uuid.UUID) (map[uuid.UUID]*versionmodel.AppVersion, error) {
	versions, err := s.appVersionRepo.UnpaginatedList(ctx, versionrepo.WithIDs(versionIDs...))
	if err != nil {
		s.logger.Error("failed to list app versions by IDs", zap.Error(err))
		return nil, fmt.Errorf("list app versions by IDs: %w", err)
	}
	mappedVersions := make(map[uuid.UUID]*versionmodel.AppVersion, len(versions))
	for _, v := range versions {
		mappedVersions[v.ID] = v
	}
	return mappedVersions, nil
}

func (s *Service) getMappedArtifacts(ctx context.Context, artifactIDs []uuid.UUID) (map[uuid.UUID]*artifactmodel.Artifact, error) {
	artifacts, err := s.artifactRepo.UnpaginatedList(ctx, artifactrepo.WithIDs(artifactIDs...))
	if err != nil {
		s.logger.Error("failed to list artifacts by IDs", zap.Error(err))
		return nil, fmt.Errorf("list artifacts by IDs: %w", err)
	}
	mappedArtifacts := make(map[uuid.UUID]*artifactmodel.Artifact, len(artifacts))
	for _, a := range artifacts {
		mappedArtifacts[a.ID] = a
	}
	return mappedArtifacts, nil
}
