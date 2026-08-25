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

package capability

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

	LockFailureResponseForUpdate(ctx context.Context, deploymentID uuid.UUID) (*deploymentmodel.FailureResponse, error)
	LockExecutionLimitsForUpdate(ctx context.Context, deploymentID uuid.UUID) (*deploymentmodel.ExecutionLimits, error)

	UpdateFailureResponse(ctx context.Context, fields []string, model *deploymentmodel.FailureResponse, deploymentID uuid.UUID) error
	UpdateExecutionLimits(ctx context.Context, fields []string, model *deploymentmodel.ExecutionLimits, deploymentID uuid.UUID) error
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
	return New(databased.DB())
}

func (r *repository) Transaction(ctx context.Context, fn func(Repository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(New(tx))
	})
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
