package deployment

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/Masterminds/semver/v3"
	"github.com/google/uuid"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	versionmodel "github.com/mikhail5545/wasmforge/internal/models/app/version"
	deploymentmodel "github.com/mikhail5545/wasmforge/internal/models/deployment"
	artifactmodel "github.com/mikhail5545/wasmforge/internal/models/storage/artifact"
	storagecore "github.com/mikhail5545/wasmforge/internal/storage/core"
	"gorm.io/gorm"
)

type ResolvedDeployment struct {
	Deployment deploymentmodel.Deployment
	App        appmodel.App
	Version    versionmodel.AppVersion
	Artifact   artifactmodel.Artifact
	ObjectRef  storagecore.ObjectRef
}

type Repository interface {
	DB() *gorm.DB
	WithTx(*gorm.DB) Repository
	ListResolvedByRoute(context.Context, uuid.UUID) ([]ResolvedDeployment, error)
	Create(context.Context, *deploymentmodel.Deployment) error
	Update(context.Context, *deploymentmodel.Deployment) error
	ListByRoute(context.Context, uuid.UUID) ([]deploymentmodel.Deployment, error)
	GetAppType(context.Context, uuid.UUID) (appmodel.Type, error)
	Get(context.Context, uuid.UUID) (*deploymentmodel.Deployment, error)
	SetEnabled(context.Context, uuid.UUID, bool) error
	Delete(context.Context, uuid.UUID) error
	AppendRevision(context.Context, *deploymentmodel.DeploymentRevision) error
	ListRevisions(context.Context, uuid.UUID) ([]deploymentmodel.DeploymentRevision, error)
	GetRevision(context.Context, uuid.UUID, uint64) (*deploymentmodel.DeploymentRevision, error)
}

type repository struct{ db *gorm.DB }

func New(db *gorm.DB) Repository                    { return &repository{db: db} }
func (r *repository) DB() *gorm.DB                  { return r.db }
func (r *repository) WithTx(tx *gorm.DB) Repository { return &repository{db: tx} }

func (r *repository) Create(ctx context.Context, model *deploymentmodel.Deployment) error {
	return r.db.WithContext(ctx).Create(model).Error
}

func (r *repository) Update(ctx context.Context, model *deploymentmodel.Deployment) error {
	// Revision is an append-only counter managed by AppendRevision.
	return r.db.WithContext(ctx).Omit("Revision").Save(model).Error
}

func (r *repository) AppendRevision(ctx context.Context, model *deploymentmodel.DeploymentRevision) error {
	result := r.db.WithContext(ctx).Model(&deploymentmodel.Deployment{}).
		Where("id = ?", model.DeploymentID).
		UpdateColumn("revision", gorm.Expr("revision + 1"))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	if err := r.db.WithContext(ctx).Model(&deploymentmodel.Deployment{}).
		Select("revision").Where("id = ?", model.DeploymentID).Scan(&model.Number).Error; err != nil {
		return err
	}
	return r.db.WithContext(ctx).Create(model).Error
}

func (r *repository) ListRevisions(ctx context.Context, deploymentID uuid.UUID) ([]deploymentmodel.DeploymentRevision, error) {
	var models []deploymentmodel.DeploymentRevision
	err := r.db.WithContext(ctx).Where("deployment_id = ?", deploymentID).Order("number DESC").Find(&models).Error
	return models, err
}

func (r *repository) GetRevision(ctx context.Context, deploymentID uuid.UUID, number uint64) (*deploymentmodel.DeploymentRevision, error) {
	var model deploymentmodel.DeploymentRevision
	err := r.db.WithContext(ctx).First(&model, "deployment_id = ? AND number = ?", deploymentID, number).Error
	return &model, err
}

func (r *repository) ListByRoute(ctx context.Context, routeID uuid.UUID) ([]deploymentmodel.Deployment, error) {
	var models []deploymentmodel.Deployment
	err := r.db.WithContext(ctx).Where("route_id = ?", routeID).Order("execution_phase ASC, `order` ASC").Find(&models).Error
	return models, err
}

func (r *repository) GetAppType(ctx context.Context, appID uuid.UUID) (appmodel.Type, error) {
	var model appmodel.App
	err := r.db.WithContext(ctx).Select("type").First(&model, "id = ?", appID).Error
	return model.Type, err
}

func (r *repository) Get(ctx context.Context, id uuid.UUID) (*deploymentmodel.Deployment, error) {
	var model deploymentmodel.Deployment
	return &model, r.db.WithContext(ctx).First(&model, "id = ?", id).Error
}

func (r *repository) SetEnabled(ctx context.Context, id uuid.UUID, enabled bool) error {
	result := r.db.WithContext(ctx).Model(&deploymentmodel.Deployment{}).Where("id = ?", id).Update("enabled", enabled)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *repository) Delete(ctx context.Context, id uuid.UUID) error {
	result := r.db.WithContext(ctx).Where("id = ? AND enabled = ?", id, false).Delete(&deploymentmodel.Deployment{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return fmt.Errorf("deployment is enabled or does not exist")
	}
	return nil
}

func (r *repository) ListResolvedByRoute(ctx context.Context, routeID uuid.UUID) ([]ResolvedDeployment, error) {
	if routeID == uuid.Nil {
		return nil, errors.New("route ID is required")
	}
	var deployments []deploymentmodel.Deployment
	if err := r.db.WithContext(ctx).Where("route_id = ? AND enabled = ?", routeID, true).
		Order("execution_phase ASC, `order` ASC").Find(&deployments).Error; err != nil {
		return nil, fmt.Errorf("list route deployments: %w", err)
	}
	resolved := make([]ResolvedDeployment, 0, len(deployments))
	for _, item := range deployments {
		entry, err := r.resolve(ctx, item)
		if err != nil {
			return nil, fmt.Errorf("resolve deployment %s: %w", item.ID, err)
		}
		resolved = append(resolved, entry)
	}
	return resolved, nil
}

func (r *repository) resolve(ctx context.Context, deployment deploymentmodel.Deployment) (ResolvedDeployment, error) {
	entry := ResolvedDeployment{Deployment: deployment}
	if err := r.db.WithContext(ctx).First(&entry.App, "id = ?", deployment.AppID).Error; err != nil {
		return entry, fmt.Errorf("load app: %w", err)
	}
	version, err := r.resolveVersion(ctx, deployment)
	if err != nil {
		return entry, err
	}
	entry.Version = version
	if err := r.db.WithContext(ctx).First(&entry.Artifact, "id = ?", version.ArtifactID).Error; err != nil {
		return entry, fmt.Errorf("load artifact: %w", err)
	}
	if entry.Artifact.AppID != nil && *entry.Artifact.AppID != deployment.AppID {
		return entry, errors.New("artifact belongs to a different app")
	}
	entry.ObjectRef = storagecore.ObjectRef{
		Bucket: storagecore.BucketType(entry.Artifact.ObjectRefBucket), Key: entry.Artifact.ObjectRefKey,
	}
	if entry.ObjectRef.Bucket == "" || entry.ObjectRef.Key == "" {
		return entry, errors.New("artifact object reference is incomplete")
	}
	return entry, nil
}

func (r *repository) resolveVersion(ctx context.Context, deployment deploymentmodel.Deployment) (versionmodel.AppVersion, error) {
	if deployment.AppVersionID != nil {
		var version versionmodel.AppVersion
		if err := r.db.WithContext(ctx).First(&version, "id = ? AND app_id = ?", *deployment.AppVersionID, deployment.AppID).Error; err != nil {
			return version, fmt.Errorf("load selected app version: %w", err)
		}
		return version, nil
	}
	constraint, err := semver.NewConstraint(deployment.AppVersionConstraint)
	if err != nil {
		return versionmodel.AppVersion{}, fmt.Errorf("parse version constraint: %w", err)
	}
	var versions []versionmodel.AppVersion
	if err := r.db.WithContext(ctx).Where("app_id = ?", deployment.AppID).Find(&versions).Error; err != nil {
		return versionmodel.AppVersion{}, fmt.Errorf("list app versions: %w", err)
	}
	type candidate struct {
		model  versionmodel.AppVersion
		semver *semver.Version
	}
	candidates := make([]candidate, 0, len(versions))
	for _, version := range versions {
		parsed, parseErr := semver.NewVersion(version.Version)
		if parseErr == nil && constraint.Check(parsed) {
			candidates = append(candidates, candidate{model: version, semver: parsed})
		}
	}
	if len(candidates) == 0 {
		return versionmodel.AppVersion{}, fmt.Errorf("no app version matches constraint %q", deployment.AppVersionConstraint)
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].semver.GreaterThan(candidates[j].semver) })
	return candidates[0].model, nil
}
