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

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	"github.com/mikhail5545/wasmforge/internal/database/pagination"
	"github.com/mikhail5545/wasmforge/internal/models/deployment"
	"gorm.io/gorm"
)

func (r *repository) get(ctx context.Context, f *filter) (*deployment.Deployment, error) {
	if !f.hasSingleID() {
		return nil, fmt.Errorf("exactly one identifier must be provided")
	}

	db := r.db.WithContext(ctx).Model(&deployment.Deployment{})
	db = applyPreloads(db, f)
	db = applyFilters(db, f)
	db = applyRequiredJoins(db, f)
	db = applyJoinFilters(db, f)

	var d deployment.Deployment
	if err := db.First(&d).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return &d, nil
}

func (r *repository) list(ctx context.Context, f *filter) ([]*deployment.Deployment, string, error) {
	db := r.db.WithContext(ctx).Model(&deployment.Deployment{})
	db = applyPreloads(db, f)
	db = applyFilters(db, f)
	db = applyRequiredJoins(db, f)
	db = applyJoinFilters(db, f)

	db, err := pagination.ApplyCursor(db, pagination.ApplyCursorParams{
		PageSize:       f.PageSize,
		PageToken:      f.PageToken,
		TableName:      (*deployment.Deployment)(nil).TableName(),
		OrderField:     f.OrderField.String(),
		OrderDirection: f.OrderDirection,
	})
	if err != nil {
		return nil, "", err
	}

	var deployments []*deployment.Deployment
	if err := db.Find(&deployments).Error; err != nil {
		return nil, "", database.MapGormError(err)
	}

	var nextPageToken string
	if len(deployments) == f.PageSize+1 {
		last := deployments[f.PageSize-1]
		cursorVal := getCursorValue(last, f.OrderField)

		nextPageToken = pagination.EncodePageToken(cursorVal, last.ID)
		deployments = deployments[:f.PageSize]
	}
	return deployments, nextPageToken, nil
}

func (r *repository) unpaginatedList(ctx context.Context, f *filter) ([]*deployment.Deployment, error) {
	db := r.db.WithContext(ctx).Model(&deployment.Deployment{})
	db = applyPreloads(db, f)
	db = applyFilters(db, f)
	db = applyRequiredJoins(db, f)
	db = applyJoinFilters(db, f)

	if f.OrderBy != "" {
		db = db.Order(f.OrderBy)
	}

	var deployments []*deployment.Deployment
	if err := db.Find(&deployments).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return deployments, nil
}

func (r *repository) count(ctx context.Context, f *filter) (int64, error) {
	var count int64

	db := r.db.WithContext(ctx).Model(&deployment.Deployment{})
	db = applyFilters(db, f)
	db = applyRequiredJoins(db, f)
	db = applyJoinFilters(db, f)

	if err := db.Count(&count).Error; err != nil {
		return 0, database.MapGormError(err)
	}
	return count, nil
}

func (r *repository) updates(ctx context.Context, updates map[string]any, f *filter) (int64, error) {
	if !f.ForceBatch && !f.hasSingleID() {
		return 0, fmt.Errorf("exactly one identifying filter must be specified")
	}
	if f.ForceBatch && !f.hasAnyID() {
		return 0, fmt.Errorf("at least one identifying filter must be specified for batch operations")
	}

	db := r.db.WithContext(ctx).Model(&deployment.Deployment{})
	db = applyFilters(db, f)

	db = db.Omit("Revision").Updates(updates)
	if db.Error != nil {
		return 0, database.MapGormError(db.Error)
	}
	return db.RowsAffected, nil
}

func (r *repository) delete(ctx context.Context, id uuid.UUID, version int64) error {
	result := r.db.WithContext(ctx).
		Where("id = ? AND version = ?", id, version).
		Delete(&deployment.Deployment{})

	if result.Error != nil {
		return database.MapGormError(result.Error)
	}

	if result.RowsAffected == 0 {
		var count int64
		if err := r.db.WithContext(ctx).Model(&deployment.Deployment{}).Where("id = ?", id).Count(&count).Error; err != nil {
			return database.MapGormError(err)
		}
		if count == 0 {
			return database.ErrNotFound
		}
		return database.ErrOptimisticLockConflict
	}
	return nil
}

func (r *repository) batchDelete(ctx context.Context, f *filter) (int64, error) {
	if !f.hasAnyID() {
		return 0, fmt.Errorf("at least one identifying filter must be specified for batch operations")
	}

	db := r.db.WithContext(ctx).Model(&deployment.Deployment{})
	db = applyFilters(db, f)

	result := db.Delete(&deployment.Deployment{})
	if result.Error != nil {
		return 0, database.MapGormError(result.Error)
	}
	return result.RowsAffected, nil
}

func (r *repository) setEnabled(ctx context.Context, enabled bool, id uuid.UUID, version int64) error {
	result := r.db.WithContext(ctx).
		Model(&deployment.Deployment{}).
		Where("id = ? AND version = ?", id, version).
		Where("enabled <> ?", enabled).
		Updates(map[string]any{
			"enabled": enabled,
			"version": gorm.Expr("version + 1"),
		})

	if result.Error != nil {
		return database.MapGormError(result.Error)
	}

	if result.RowsAffected == 0 {
		var count int64
		if err := r.db.WithContext(ctx).Model(&deployment.Deployment{}).Where("id = ?", id).Count(&count).Error; err != nil {
			return database.MapGormError(err)
		}
		if count == 0 {
			return database.ErrNotFound
		}
		return database.ErrOptimisticLockConflict
	}
	return nil
}

func (r *repository) batchSetEnabled(ctx context.Context, enabled bool, f *filter) (int64, error) {
	if !f.hasAnyID() {
		return 0, fmt.Errorf("at least one identifying filter must be specified for batch operations")
	}

	db := r.db.WithContext(ctx).Model(&deployment.Deployment{})
	db = applyFilters(db, f)

	updates := map[string]any{
		"enabled": enabled,
		"version": gorm.Expr("version + 1"),
	}

	result := db.Where("enabled <> ?", enabled).Updates(updates)
	if result.Error != nil {
		return 0, database.MapGormError(result.Error)
	}

	return result.RowsAffected, nil
}
