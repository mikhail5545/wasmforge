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

package app

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	"github.com/mikhail5545/wasmforge/internal/database/pagination"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	"gorm.io/gorm"
)

func (r *repository) get(ctx context.Context, f *filter) (*appmodel.App, error) {
	if !f.hasSingleID() {
		return nil, fmt.Errorf("exactly one identifier must be provided")
	}

	var app appmodel.App
	db := r.db.WithContext(ctx)
	db = applyStatuses(db, f)
	db = applyFilters(db, f)

	if len(f.Fields) > 0 {
		db = db.Select(f.Fields)
	}

	if err := db.First(&app).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return &app, nil
}

func (r *repository) list(ctx context.Context, f *filter) ([]*appmodel.App, string, error) {
	db := r.db.WithContext(ctx)
	db = applyStatuses(db, f)
	db = applyFilters(db, f)

	db, err := pagination.ApplyCursor(db, pagination.ApplyCursorParams{
		PageSize:       f.PageSize,
		PageToken:      f.PageToken,
		OrderField:     f.OrderField.String(),
		OrderDirection: f.OrderDirection,
		TableName:      (&appmodel.App{}).TableName(),
	})
	if err != nil {
		return nil, "", err
	}

	var apps []*appmodel.App
	if err := db.Find(&apps).Error; err != nil {
		return nil, "", database.MapGormError(err)
	}

	var nextPageToken string
	if len(apps) == f.PageSize+1 {
		last := apps[f.PageSize-1]
		nextPageToken = pagination.EncodePageToken(getCursorValue(last, f.OrderField), last.ID)
		apps = apps[:f.PageSize]
	}
	return apps, nextPageToken, nil
}

func (r *repository) unpaginatedList(ctx context.Context, f *filter) ([]*appmodel.App, error) {
	db := r.db.WithContext(ctx)
	db = applyStatuses(db, f)
	db = applyFilters(db, f)

	var apps []*appmodel.App
	if err := db.Find(&apps).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return apps, nil
}

func (r *repository) count(ctx context.Context, f *filter) (int64, error) {
	db := r.db.WithContext(ctx)
	db = applyStatuses(db, f)
	db = applyFilters(db, f)

	var count int64
	if err := db.Model(&appmodel.App{}).Count(&count).Error; err != nil {
		return 0, database.MapGormError(err)
	}
	return count, nil
}

func (r *repository) archive(ctx context.Context, id uuid.UUID, version int64) error {
	result := r.db.WithContext(ctx).
		Model(&appmodel.App{}).
		Where("id = ? AND version = ?", id, version).
		Where("status <> ? AND deleted_at IS NULL", appmodel.StatusArchived).
		Updates(map[string]any{
			"deleted_at": gorm.Expr("NOW()"),
			"status":     appmodel.StatusArchived,
			"version":    gorm.Expr("version + 1"),
		})

	if result.Error != nil {
		return database.MapGormError(result.Error)
	}

	if result.RowsAffected == 0 {
		var count int64
		err := r.db.WithContext(ctx).Model(&appmodel.App{}).Where("id = ?", id).Count(&count).Error
		if err != nil {
			return database.MapGormError(err)
		}
		if count == 0 {
			return database.ErrNotFound
		}
		return database.ErrOptimisticLockConflict
	}

	return nil
}

func (r *repository) batchArchive(ctx context.Context, f *filter) (int64, error) {
	if !f.hasAnyID() {
		return 0, fmt.Errorf("at least one identifying filter must be specified for batch operations")
	}

	db := r.db.WithContext(ctx).Model(&appmodel.App{})
	db = applyFilters(db, f)

	result := db.Where("status <> ? AND deleted_at IS NULL", appmodel.StatusArchived).Updates(map[string]any{
		"deleted_at": gorm.Expr("NOW()"),
		"status":     appmodel.StatusArchived,
		"version":    gorm.Expr("version + 1"),
	})
	if result.Error != nil {
		return 0, database.MapGormError(result.Error)
	}
	return result.RowsAffected, nil
}

func (r *repository) restore(ctx context.Context, id uuid.UUID, version int64) error {
	result := r.db.WithContext(ctx).
		Unscoped().
		Model(&appmodel.App{}).
		Where("id = ? AND version = ?", id, version).
		Where("status = ? AND deleted_at IS NOT NULL", appmodel.StatusArchived).
		Updates(map[string]any{
			"deleted_at": nil,
			"status":     appmodel.StatusActive,
			"version":    gorm.Expr("version + 1"),
		})

	if result.Error != nil {
		return database.MapGormError(result.Error)
	}

	if result.RowsAffected == 0 {
		var count int64
		err := r.db.WithContext(ctx).Model(&appmodel.App{}).Where("id = ?", id).Count(&count).Error
		if err != nil {
			return database.MapGormError(err)
		}
		if count == 0 {
			return database.ErrNotFound
		}
		return database.ErrOptimisticLockConflict
	}

	return nil
}

func (r *repository) batchRestore(ctx context.Context, f *filter) (int64, error) {
	if !f.hasAnyID() {
		return 0, fmt.Errorf("at least one identifying filter must be specified for batch operations")
	}

	db := r.db.WithContext(ctx).Unscoped().Model(&appmodel.App{})
	db = applyFilters(db, f)

	result := db.Where("status = ? AND deleted_at IS NOT NULL", appmodel.StatusArchived).Updates(map[string]any{
		"deleted_at": nil,
		"status":     appmodel.StatusActive,
		"version":    gorm.Expr("version + 1"),
	})
	if result.Error != nil {
		return 0, database.MapGormError(result.Error)
	}
	return result.RowsAffected, nil
}

func (r *repository) delete(ctx context.Context, id uuid.UUID, version int64) error {
	result := r.db.WithContext(ctx).
		Unscoped().
		Model(&appmodel.App{}).
		Where("id = ? AND version = ?", id, version).
		Where("status = ? AND deleted_at IS NOT NULL", appmodel.StatusArchived).
		Delete(&appmodel.App{})

	if result.Error != nil {
		return database.MapGormError(result.Error)
	}

	if result.RowsAffected == 0 {
		return database.ErrOptimisticLockConflict
	}

	return nil
}

func (r *repository) batchDelete(ctx context.Context, f *filter) (int64, error) {
	if !f.hasAnyID() {
		return 0, fmt.Errorf("at least one identifying filter must be specified for batch operations")
	}

	db := r.db.WithContext(ctx).Unscoped().Model(&appmodel.App{})
	db = applyFilters(db, f)

	result := db.Where("status = ? AND deleted_at IS NOT NULL", appmodel.StatusArchived).Delete(&appmodel.App{})
	if result.Error != nil {
		return 0, database.MapGormError(result.Error)
	}
	return result.RowsAffected, nil
}
