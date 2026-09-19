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
	"fmt"

	"github.com/Masterminds/semver/v3"
	"github.com/google/uuid"
	apprepo "github.com/mikhail5545/wasmforge/internal/database/app"
	versionrepo "github.com/mikhail5545/wasmforge/internal/database/app/version"
	deploymentrepo "github.com/mikhail5545/wasmforge/internal/database/deployment"
	objectrepo "github.com/mikhail5545/wasmforge/internal/database/storage/object"
	serviceerrors "github.com/mikhail5545/wasmforge/internal/errors"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	versionmodel "github.com/mikhail5545/wasmforge/internal/models/app/version"
	deploymentmodel "github.com/mikhail5545/wasmforge/internal/models/deployment"
	objectmodel "github.com/mikhail5545/wasmforge/internal/models/storage/object"
	storagecore "github.com/mikhail5545/wasmforge/internal/storage/core"
	"go.uber.org/zap"
)

type ResolvedDeployment struct {
	Deployment      *deploymentmodel.Deployment
	App             *appmodel.App
	Version         *versionmodel.AppVersion
	ArtifactObject  *objectmodel.ArtifactObject
	VersionArtifact *versionmodel.AppVersionArtifact
	ObjectRef       storagecore.ObjectRef
}

func (s *Service) listResolvedByRoute(ctx context.Context, routeID uuid.UUID) ([]ResolvedDeployment, error) {
	deployments, err := s.uow.Deployments().UnpaginatedList(ctx,
		deploymentrepo.WithRouteIDs(routeID),
		deploymentrepo.WithEnabled(true),
		deploymentrepo.WithPreloads(deploymentrepo.PreloadExecutionLimits, deploymentrepo.PreloadFailureResponse),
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

	unresolvedVersions, err := s.uow.AppVersions().UnpaginatedList(ctx, versionrepo.WithAppIDs(unresolvedAppIDs...))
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

	allResolvedVersionIDs := make(uuid.UUIDs, 0, len(resolved))
	for _, r := range resolved {
		if r.Version != nil {
			allResolvedVersionIDs = append(allResolvedVersionIDs, r.Version.ID)
		}
	}

	mappedVersionArtifacts, err := s.getMappedVersionArtifacts(ctx, allResolvedVersionIDs)
	if err != nil {
		return nil, err
	}
	if len(mappedVersionArtifacts) == 0 {
		return []ResolvedDeployment{}, nil
	}

	artefactObjectIDs := make(uuid.UUIDs, 0, len(mappedVersionArtifacts))
	for _, a := range mappedVersionArtifacts {
		artefactObjectIDs = append(artefactObjectIDs, a.ArtifactObjectID)
	}

	mappedObjects, err := s.getMappedArtifactObjects(ctx, artefactObjectIDs)
	if err != nil {
		return nil, err
	}
	if len(mappedObjects) == 0 {
		return []ResolvedDeployment{}, nil
	}

	for i := range resolved {
		r := &resolved[i]

		if r.Version == nil {
			continue
		}

		versionArtifact, ok := mappedVersionArtifacts[r.Version.ID]
		if !ok {
			s.logger.Error("app version artifact not found for version", zap.String("version_id", r.Version.ID.String()))
			return nil, serviceerrors.NewNotFoundError(fmt.Sprintf(
				"app version artifact not found for version %s",
				r.Version.ID,
			))
		}

		obj, ok := mappedObjects[versionArtifact.ArtifactObjectID]
		if !ok {
			s.logger.Error("artifact not found for version artifact",
				zap.String("version_id", r.Version.ID.String()),
				zap.String("artifact_id", r.Version.Artifact.ArtifactObjectID.String()))
			return nil, serviceerrors.NewNotFoundError(fmt.Sprintf(
				"artifact %s not found for version artifact %s",
				r.Version.Artifact.ArtifactObjectID, r.Version.ID,
			))
		}
		objRef := storagecore.ObjectRef{
			Bucket: storagecore.BucketType(obj.Bucket),
			Key:    obj.Key,
		}
		if objRef.Bucket == "" || objRef.Key == "" {
			return nil, fmt.Errorf("artifact %s object reference is incomplete", obj.ID)
		}

		r.ArtifactObject = obj
		r.ObjectRef = objRef
		r.VersionArtifact = versionArtifact
		r.ArtifactObject = obj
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

		if version.AppID != deployment.AppID {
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
	apps, err := s.uow.Apps().UnpaginatedList(ctx, apprepo.WithIDs(appIDs...), apprepo.WithStatuses(appmodel.StatusActive))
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
	versions, err := s.uow.AppVersions().UnpaginatedList(ctx, versionrepo.WithIDs(versionIDs...), versionrepo.WithPreloads(versionrepo.PreloadArtifact))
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

func (s *Service) getMappedArtifactObjects(ctx context.Context, artifactIDs []uuid.UUID) (map[uuid.UUID]*objectmodel.ArtifactObject, error) {
	objects, err := s.uow.Objects().UnpaginatedList(ctx, objectrepo.WithIDs(artifactIDs...))
	if err != nil {
		s.logger.Error("failed to list artifacts by IDs", zap.Error(err))
		return nil, fmt.Errorf("list artifacts by IDs: %w", err)
	}
	mappedArtifacts := make(map[uuid.UUID]*objectmodel.ArtifactObject, len(objects))
	for _, o := range objects {
		mappedArtifacts[o.ID] = o
	}
	return mappedArtifacts, nil
}

func (s *Service) getMappedVersionArtifacts(ctx context.Context, versionIDs uuid.UUIDs) (map[uuid.UUID]*versionmodel.AppVersionArtifact, error) {
	versionArtifacts, err := s.uow.AppVersions().ListArtifacts(ctx, versionIDs...)
	if err != nil {
		s.logger.Error("failed to list app version artifacts", zap.Error(err))
		return nil, fmt.Errorf("failed to list app version artifacts: %w", err)
	}
	mappedArtifacts := make(map[uuid.UUID]*versionmodel.AppVersionArtifact, len(versionArtifacts))
	for _, a := range versionArtifacts {
		mappedArtifacts[a.AppVersionID] = a
	}
	return mappedArtifacts, nil
}
