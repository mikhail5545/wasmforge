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

package revision

import (
	"context"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	revisionmodel "github.com/mikhail5545/wasmforge/internal/models/deployment/revision"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Repository interface {
	DB() *gorm.DB
	WithTx(databased database.Databased) Repository
	Transaction(ctx context.Context, fn func(Repository) error) error
	Get(ctx context.Context, opt ...FilterOption) (*revisionmodel.DeploymentRevision, error)
	List(ctx context.Context, opt ...FilterOption) ([]*revisionmodel.DeploymentRevision, string, error)
	UnpaginatedList(ctx context.Context, opt ...FilterOption) ([]*revisionmodel.DeploymentRevision, error)
	Count(ctx context.Context, opt ...FilterOption) (int64, error)
	LockFailureResponseForUpdate(ctx context.Context, revisionID uuid.UUID) (*revisionmodel.FailureResponse, error)
	LockExecutionLimitsForUpdate(ctx context.Context, revisionID uuid.UUID) (*revisionmodel.ExecutionLimits, error)
	UpdateFailureResponse(ctx context.Context, fields []string, model *revisionmodel.FailureResponse, revisionID uuid.UUID) error
	UpdateExecutionLimits(ctx context.Context, fields []string, model *revisionmodel.ExecutionLimits, revisionID uuid.UUID) error
	Create(ctx context.Context, revision *revisionmodel.DeploymentRevision) error
	CreateExecutionLimits(ctx context.Context, executionLimits *revisionmodel.ExecutionLimits) error
	CreateFailureResponse(ctx context.Context, failureResponse *revisionmodel.FailureResponse) error
	LockForUpdate(ctx context.Context, revisionID uuid.UUID) (*revisionmodel.DeploymentRevision, error)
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

func (r *repository) Get(ctx context.Context, opt ...FilterOption) (*revisionmodel.DeploymentRevision, error) {
	return r.get(ctx, newFilter(opt...))
}

func (r *repository) List(ctx context.Context, opt ...FilterOption) ([]*revisionmodel.DeploymentRevision, string, error) {
	return r.list(ctx, newFilter(opt...))
}

func (r *repository) UnpaginatedList(ctx context.Context, opt ...FilterOption) ([]*revisionmodel.DeploymentRevision, error) {
	return r.unpaginatedList(ctx, newFilter(opt...))
}

func (r *repository) Count(ctx context.Context, opt ...FilterOption) (int64, error) {
	return r.count(ctx, newFilter(opt...))
}

func (r *repository) LockFailureResponseForUpdate(ctx context.Context, revisionID uuid.UUID) (*revisionmodel.FailureResponse, error) {
	var failureResponse revisionmodel.FailureResponse

	db := r.db.WithContext(ctx).
		Model(&revisionmodel.FailureResponse{}).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("deployment_revision_id = ?", revisionID)

	if err := db.First(&failureResponse).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return &failureResponse, nil
}

func (r *repository) LockExecutionLimitsForUpdate(ctx context.Context, revisionID uuid.UUID) (*revisionmodel.ExecutionLimits, error) {
	var executionLimits revisionmodel.ExecutionLimits

	db := r.db.WithContext(ctx).
		Model(&revisionmodel.ExecutionLimits{}).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("deployment_revision_id = ?", revisionID)

	if err := db.First(&executionLimits).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return &executionLimits, nil
}

func (r *repository) UpdateFailureResponse(ctx context.Context, fields []string, model *revisionmodel.FailureResponse, revisionID uuid.UUID) error {
	if len(fields) == 0 {
		return nil
	}

	db := r.db.WithContext(ctx).
		Model(&revisionmodel.FailureResponse{}).
		Where("deployment_revision_id = ?", revisionID).
		Select(fields)

	if err := db.Updates(model).Error; err != nil {
		return database.MapGormError(err)
	}
	return nil
}

func (r *repository) UpdateExecutionLimits(ctx context.Context, fields []string, model *revisionmodel.ExecutionLimits, revisionID uuid.UUID) error {
	if len(fields) == 0 {
		return nil
	}

	db := r.db.WithContext(ctx).
		Model(&revisionmodel.ExecutionLimits{}).
		Where("deployment_revision_id = ?", revisionID).
		Select(fields)

	if err := db.Updates(model).Error; err != nil {
		return database.MapGormError(err)
	}
	return nil
}

func (r *repository) Create(ctx context.Context, revision *revisionmodel.DeploymentRevision) error {
	if err := r.db.WithContext(ctx).Create(revision).Error; err != nil {
		return database.MapGormError(err)
	}
	return nil
}

func (r *repository) CreateExecutionLimits(ctx context.Context, executionLimits *revisionmodel.ExecutionLimits) error {
	if err := r.db.WithContext(ctx).Create(executionLimits).Error; err != nil {
		return database.MapGormError(err)
	}
	return nil
}

func (r *repository) CreateFailureResponse(ctx context.Context, failureResponse *revisionmodel.FailureResponse) error {
	if err := r.db.WithContext(ctx).Create(failureResponse).Error; err != nil {
		return database.MapGormError(err)
	}
	return nil
}

func (r *repository) LockForUpdate(ctx context.Context, revisionID uuid.UUID) (*revisionmodel.DeploymentRevision, error) {
	var revision revisionmodel.DeploymentRevision

	db := r.db.WithContext(ctx).
		Model(&revisionmodel.DeploymentRevision{}).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ?", revisionID)

	if err := db.First(&revision).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return &revision, nil
}
