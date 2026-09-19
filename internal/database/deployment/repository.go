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

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	deploymentmodel "github.com/mikhail5545/wasmforge/internal/models/deployment"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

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
	Enable(ctx context.Context, id uuid.UUID, version int64) error
	Disable(ctx context.Context, id uuid.UUID, version int64) error
	BatchEnable(ctx context.Context, opt ...FilterOption) (int64, error)
	BatchDisable(ctx context.Context, opt ...FilterOption) (int64, error)
	Delete(ctx context.Context, id uuid.UUID, version int64) error
	BatchDelete(ctx context.Context, opt ...FilterOption) (int64, error)
	Update(ctx context.Context, fields []string, model *deploymentmodel.Deployment, id uuid.UUID, version int64) error
	CreateFailureResponse(ctx context.Context, model *deploymentmodel.FailureResponse) error
	CreateExecutionLimits(ctx context.Context, model *deploymentmodel.ExecutionLimits) error
	GetFailureResponse(ctx context.Context, deploymentID uuid.UUID) (*deploymentmodel.FailureResponse, error)
	GetExecutionLimits(ctx context.Context, deploymentID uuid.UUID) (*deploymentmodel.ExecutionLimits, error)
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

func (r *repository) Enable(ctx context.Context, id uuid.UUID, version int64) error {
	return r.setEnabled(ctx, true, id, version)
}

func (r *repository) BatchEnable(ctx context.Context, opt ...FilterOption) (int64, error) {
	return r.batchSetEnabled(ctx, true, newFilter(opt...))
}

func (r *repository) Disable(ctx context.Context, id uuid.UUID, version int64) error {
	return r.setEnabled(ctx, false, id, version)
}

func (r *repository) BatchDisable(ctx context.Context, opt ...FilterOption) (int64, error) {
	return r.batchSetEnabled(ctx, false, newFilter(opt...))
}

func (r *repository) Delete(ctx context.Context, id uuid.UUID, version int64) error {
	return r.delete(ctx, id, version)
}

func (r *repository) BatchDelete(ctx context.Context, opt ...FilterOption) (int64, error) {
	return r.batchDelete(ctx, newFilter(opt...))
}

func (r *repository) Update(ctx context.Context, fields []string, model *deploymentmodel.Deployment, id uuid.UUID, version int64) error {
	if len(fields) == 0 {
		return nil
	}

	model.Version += 1
	fields = append(fields, "version")

	res := r.db.WithContext(ctx).
		Model(&deploymentmodel.Deployment{}).
		Where("id = ? AND version = ?", id, version).
		Select(fields).
		Updates(model)

	if res.Error != nil {
		return database.MapGormError(res.Error)
	}

	if res.RowsAffected == 0 {
		var count int64
		if err := r.db.WithContext(ctx).Model(&deploymentmodel.Deployment{}).Where("id = ?", id).Count(&count).Error; err != nil {
			return database.MapGormError(err)
		}
		if count == 0 {
			return database.ErrNotFound
		}
		return database.ErrOptimisticLockConflict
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

func (r *repository) GetFailureResponse(ctx context.Context, deploymentID uuid.UUID) (*deploymentmodel.FailureResponse, error) {
	var failureResponse deploymentmodel.FailureResponse

	if err := r.db.WithContext(ctx).
		Model(&deploymentmodel.FailureResponse{}).
		Where("deployment_id = ?", deploymentID).
		First(&failureResponse).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return &failureResponse, nil
}

func (r *repository) GetExecutionLimits(ctx context.Context, deploymentID uuid.UUID) (*deploymentmodel.ExecutionLimits, error) {
	var executionLimits deploymentmodel.ExecutionLimits

	if err := r.db.WithContext(ctx).
		Model(&deploymentmodel.ExecutionLimits{}).
		Where("deployment_id = ?", deploymentID).
		First(&executionLimits).Error; err != nil {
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
