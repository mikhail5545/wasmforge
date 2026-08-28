package deployment

import (
	"context"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	versionmodel "github.com/mikhail5545/wasmforge/internal/models/app/version"
	deploymentmodel "github.com/mikhail5545/wasmforge/internal/models/deployment"
	revisionmodel "github.com/mikhail5545/wasmforge/internal/models/deployment/revision"
	artifactmodel "github.com/mikhail5545/wasmforge/internal/models/storage/artifact"
	storagecore "github.com/mikhail5545/wasmforge/internal/storage/core"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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
	WithTx(databased database.Databased) Repository
	Transaction(ctx context.Context, fn func(Repository) error) error
	Create(context.Context, ...*deploymentmodel.Deployment) error
	Get(ctx context.Context, opt ...FilterOption) (*deploymentmodel.Deployment, error)
	List(ctx context.Context, opt ...FilterOption) ([]*deploymentmodel.Deployment, string, error)
	UnpaginatedList(ctx context.Context, opt ...FilterOption) ([]*deploymentmodel.Deployment, error)
	Updates(ctx context.Context, updates map[string]any, opt ...FilterOption) (int64, error)
	Count(ctx context.Context, opt ...FilterOption) (int64, error)
	Enable(ctx context.Context, opt ...FilterOption) error
	Disable(ctx context.Context, opt ...FilterOption) error
	Delete(ctx context.Context, opt ...FilterOption) error
	AppendRevision(ctx context.Context, model *revisionmodel.DeploymentRevision) error
	LockForUpdate(ctx context.Context, id uuid.UUID) (*deploymentmodel.Deployment, error)
	Update(ctx context.Context, fields []string, model *deploymentmodel.Deployment, id uuid.UUID) error
	CreateFailureResponse(ctx context.Context, model *deploymentmodel.FailureResponse) error
	CreateExecutionLimits(ctx context.Context, model *deploymentmodel.ExecutionLimits) error
	LockFailureResponseForUpdate(ctx context.Context, deploymentID uuid.UUID) (*deploymentmodel.FailureResponse, error)
	LockExecutionLimitsForUpdate(ctx context.Context, deploymentID uuid.UUID) (*deploymentmodel.ExecutionLimits, error)
	UpdateFailureResponse(ctx context.Context, fields []string, model *deploymentmodel.FailureResponse, deploymentID uuid.UUID) error
	UpdateExecutionLimits(ctx context.Context, fields []string, model *deploymentmodel.ExecutionLimits, deploymentID uuid.UUID) error
	DeleteExecutionLimits(ctx context.Context, deploymentID uuid.UUID) error
	DeleteFailureResponse(ctx context.Context, deploymentID uuid.UUID) error
	UpsertExecutionLimits(ctx context.Context, model *deploymentmodel.ExecutionLimits) error
	UpsertFailureResponse(ctx context.Context, model *deploymentmodel.FailureResponse) error
}

type Preload string

const (
	PreloadExecutionLimits Preload = "ExecutionLimits"
	PreloadFailureResponse Preload = "FailureResponse"
)

func (p Preload) String() string {
	return string(p)
}

type repository struct {
	db *gorm.DB
}

func New(db *gorm.DB) Repository {
	return &repository{db: db}
}

func (r *repository) DB() *gorm.DB {
	return r.db
}

func (r *repository) WithTx(databased database.Databased) Repository {
	return &repository{db: databased.DB()}
}

func (r *repository) Transaction(ctx context.Context, fn func(Repository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(New(tx))
	})
}

func (r *repository) Create(ctx context.Context, deployments ...*deploymentmodel.Deployment) error {
	return r.db.WithContext(ctx).Create(&deployments).Error
}

func (r *repository) AppendRevision(ctx context.Context, model *revisionmodel.DeploymentRevision) error {
	result := r.db.WithContext(ctx).Model(&deploymentmodel.Deployment{}).
		Where("id = ?", model.DeploymentID).
		UpdateColumn("revision", gorm.Expr("revision + 1"))
	if result.Error != nil {
		return database.MapGormError(result.Error)
	}
	if result.RowsAffected != 1 {
		return database.ErrNotFound
	}
	if err := r.db.WithContext(ctx).Model(&deploymentmodel.Deployment{}).
		Select("revision").Where("id = ?", model.DeploymentID).Scan(&model.Number).Error; err != nil {
		return database.MapGormError(err)
	}
	if err := r.db.WithContext(ctx).Create(model).Error; err != nil {
		return database.MapGormError(err)
	}
	return nil
}

func (r *repository) Get(ctx context.Context, opt ...FilterOption) (*deploymentmodel.Deployment, error) {
	return r.get(ctx, newFilter(opt...))
}

func (r *repository) List(ctx context.Context, opt ...FilterOption) ([]*deploymentmodel.Deployment, string, error) {
	return r.list(ctx, newFilter(opt...))
}

func (r *repository) UnpaginatedList(ctx context.Context, opt ...FilterOption) ([]*deploymentmodel.Deployment, error) {
	return r.unpaginatedList(ctx, newFilter(opt...))
}

func (r *repository) Updates(ctx context.Context, updates map[string]any, opt ...FilterOption) (int64, error) {
	return r.updates(ctx, updates, newFilter(opt...))
}

func (r *repository) Enable(ctx context.Context, opt ...FilterOption) error {
	return r.setEnabled(ctx, true, newFilter(opt...))
}

func (r *repository) Disable(ctx context.Context, opt ...FilterOption) error {
	return r.setEnabled(ctx, false, newFilter(opt...))
}

func (r *repository) Delete(ctx context.Context, opt ...FilterOption) error {
	return r.delete(ctx, newFilter(opt...))
}

func (r *repository) LockForUpdate(ctx context.Context, id uuid.UUID) (*deploymentmodel.Deployment, error) {
	var deployment deploymentmodel.Deployment

	db := r.db.WithContext(ctx).
		Model(&deploymentmodel.Deployment{}).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ?", id)

	if err := db.First(&deployment).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return &deployment, nil
}

func (r *repository) Update(ctx context.Context, fields []string, model *deploymentmodel.Deployment, id uuid.UUID) error {
	if len(fields) == 0 {
		return nil
	}

	db := r.db.WithContext(ctx).
		Model(&deploymentmodel.Deployment{}).
		Where("id = ?", id).
		Select(fields)

	if err := db.Updates(model).Error; err != nil {
		return database.MapGormError(err)
	}
	return nil
}

func (r *repository) CreateFailureResponse(ctx context.Context, model *deploymentmodel.FailureResponse) error {
	if err := r.db.WithContext(ctx).Create(model).Error; err != nil {
		return database.MapGormError(err)
	}
	return nil
}

func (r *repository) CreateExecutionLimits(ctx context.Context, model *deploymentmodel.ExecutionLimits) error {
	if err := r.db.WithContext(ctx).Create(model).Error; err != nil {
		return database.MapGormError(err)
	}
	return nil
}

func (r *repository) LockFailureResponseForUpdate(ctx context.Context, deploymentID uuid.UUID) (*deploymentmodel.FailureResponse, error) {
	var failureResponse deploymentmodel.FailureResponse

	db := r.db.WithContext(ctx).
		Model(&deploymentmodel.FailureResponse{}).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("deployment_id = ?", deploymentID)

	if err := db.First(&failureResponse).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return &failureResponse, nil
}

func (r *repository) LockExecutionLimitsForUpdate(ctx context.Context, deploymentID uuid.UUID) (*deploymentmodel.ExecutionLimits, error) {
	var executionLimits deploymentmodel.ExecutionLimits

	db := r.db.WithContext(ctx).
		Model(&deploymentmodel.ExecutionLimits{}).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("deployment_id = ?", deploymentID)

	if err := db.First(&executionLimits).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return &executionLimits, nil
}

func (r *repository) UpdateFailureResponse(ctx context.Context, fields []string, model *deploymentmodel.FailureResponse, deploymentID uuid.UUID) error {
	if len(fields) == 0 {
		return nil
	}

	db := r.db.WithContext(ctx).
		Model(&deploymentmodel.FailureResponse{}).
		Where("deployment_id = ?", deploymentID).
		Select(fields)

	if err := db.Updates(model).Error; err != nil {
		return database.MapGormError(err)
	}
	return nil
}

func (r *repository) UpdateExecutionLimits(ctx context.Context, fields []string, model *deploymentmodel.ExecutionLimits, deploymentID uuid.UUID) error {
	if len(fields) == 0 {
		return nil
	}

	db := r.db.WithContext(ctx).
		Model(&deploymentmodel.ExecutionLimits{}).
		Where("deployment_id = ?", deploymentID).
		Select(fields)

	if err := db.Updates(model).Error; err != nil {
		return database.MapGormError(err)
	}
	return nil
}

func (r *repository) DeleteExecutionLimits(ctx context.Context, deploymentID uuid.UUID) error {
	if err := r.db.WithContext(ctx).
		Where("deployment_id = ?", deploymentID).
		Delete(&deploymentmodel.ExecutionLimits{}).Error; err != nil {
		return database.MapGormError(err)
	}
	return nil
}

func (r *repository) DeleteFailureResponse(ctx context.Context, deploymentID uuid.UUID) error {
	if err := r.db.WithContext(ctx).
		Where("deployment_id = ?", deploymentID).
		Delete(&deploymentmodel.FailureResponse{}).Error; err != nil {
		return database.MapGormError(err)
	}
	return nil
}

func (r *repository) UpsertExecutionLimits(ctx context.Context, model *deploymentmodel.ExecutionLimits) error {
	err := r.db.WithContext(ctx).
		Model(&deploymentmodel.ExecutionLimits{}).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{
				{Name: "deployment_id"},
			},
			DoUpdates: clause.AssignmentColumns([]string{
				"max_memory_bytes",
				"timeout_ms",
				"fuel",
				"max_request_body_bytes",
				"max_response_body_bytes",
				"max_host_calls",
				"max_concurrency",
				"updated_at",
			}),
		}).
		Create(model).Error
	if err != nil {
		return database.MapGormError(err)
	}
	return nil
}

func (r *repository) UpsertFailureResponse(ctx context.Context, model *deploymentmodel.FailureResponse) error {
	err := r.db.WithContext(ctx).
		Model(&deploymentmodel.FailureResponse{}).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{
				{Name: "deployment_id"},
			},
			DoUpdates: clause.AssignmentColumns([]string{
				"status_code",
				"body",
				"updated_at",
			}),
		}).
		Create(model).Error
	if err != nil {
		return database.MapGormError(err)
	}
	return nil
}

func (r *repository) Count(ctx context.Context, opt ...FilterOption) (int64, error) {
	return r.count(ctx, newFilter(opt...))
}
