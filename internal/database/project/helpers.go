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

package project

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	"github.com/mikhail5545/wasmforge/internal/database/pagination"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	projectmodel "github.com/mikhail5545/wasmforge/internal/models/project"
	"gorm.io/gorm"
)

func (r *repository) get(ctx context.Context, f *filter) (*projectmodel.Project, error) {
	if !f.hasSingleID() && !f.hasSingleSlug() {
		return nil, fmt.Errorf("exactly one of ID or Slug must be provided")
	}
	db := applyStatusFilters(r.db.WithContext(ctx), f)
	db = applyFilters(db, f)

	var project projectmodel.Project
	if err := db.First(&project).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return &project, nil
}

func (r *repository) list(ctx context.Context, f *filter) ([]*projectmodel.Project, string, error) {
	db := applyStatusFilters(r.db.WithContext(ctx), f)
	db = applyFilters(db, f)
	db = applySearch(db, f, r.likeEscaper)

	db, err := pagination.ApplyCursor(db, pagination.ApplyCursorParams{
		PageSize:       f.PageSize,
		PageToken:      f.PageToken,
		OrderField:     f.OrderField.String(),
		OrderDirection: f.OrderDirection,
		TableName:      (&projectmodel.Project{}).TableName(),
	})
	if err != nil {
		return nil, "", err
	}

	var projects []*projectmodel.Project
	if err := db.Find(&projects).Error; err != nil {
		return nil, "", database.MapGormError(err)
	}

	var nextPageToken string
	if len(projects) == f.PageSize+1 {
		last := projects[f.PageSize-1]
		nextPageToken = pagination.EncodePageToken(getCursorValue(last, f.OrderField), last.ID)
		projects = projects[:f.PageSize]
	}
	return projects, nextPageToken, nil
}

func (r *repository) unpaginatedList(ctx context.Context, f *filter) ([]*projectmodel.Project, error) {
	if !f.hasAnyID() {
		return nil, fmt.Errorf("at least one ID must be provided for unpaginated list")
	}

	db := applyStatusFilters(r.db.WithContext(ctx), f)
	db = applyFilters(db, f)
	db = applySearch(db, f, r.likeEscaper)

	var projects []*projectmodel.Project
	if err := db.Find(&projects).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return projects, nil
}

func (r *repository) count(ctx context.Context, f *filter) (int64, error) {
	db := applyStatusFilters(r.db.WithContext(ctx), f)
	db = applyFilters(db, f)

	var count int64
	if err := db.Model(&projectmodel.Project{}).Count(&count).Error; err != nil {
		return 0, database.MapGormError(err)
	}
	return count, nil
}

func (r *repository) archive(ctx context.Context, id uuid.UUID, version int64) error {
	res := r.db.WithContext(ctx).
		Model(&projectmodel.Project{}).
		Where("id = ? AND version = ?", id, version).
		Where("status <> ? AND deleted_at IS NULL", projectmodel.StatusArchived).
		Updates(map[string]any{
			"deleted_at": gorm.Expr("NOW()"),
			"status":     appmodel.StatusArchived,
			"version":    gorm.Expr("version + 1"),
		})

	if res.Error != nil {
		return database.MapGormError(res.Error)
	}

	if res.RowsAffected == 0 {
		var count int64
		if err := r.db.WithContext(ctx).
			Model(&projectmodel.Project{}).
			Where("id = ?", id).
			Count(&count).Error; err != nil {
			return database.MapGormError(err)
		}
		if count == 0 {
			return database.ErrNotFound
		}
		return database.ErrOptimisticLockConflict
	}

	return nil
}

func (r *repository) restore(ctx context.Context, id uuid.UUID, version int64) error {
	res := r.db.WithContext(ctx).
		Unscoped().
		Model(&projectmodel.Project{}).
		Where("id = ? AND version = ?", id, version).
		Where("status = ? AND deleted_at IS NOT NULL", projectmodel.StatusArchived).
		Updates(map[string]any{
			"deleted_at": nil,
			"status":     appmodel.StatusActive,
			"version":    gorm.Expr("version + 1"),
		})
	if res.Error != nil {
		return database.MapGormError(res.Error)
	}

	if res.RowsAffected == 0 {
		var count int64
		if err := r.db.WithContext(ctx).
			Model(&projectmodel.Project{}).
			Where("id = ?", id).
			Count(&count).Error; err != nil {
			return database.MapGormError(err)
		}
		if count == 0 {
			return database.ErrNotFound
		}
		return database.ErrOptimisticLockConflict
	}

	return nil
}

func (r *repository) delete(ctx context.Context, id uuid.UUID, version int64) error {
	res := r.db.WithContext(ctx).
		Unscoped().
		Model(&projectmodel.Project{}).
		Where("id = ? AND version = ?", id, version).
		Delete(&projectmodel.Project{})
	if res.Error != nil {
		return database.MapGormError(res.Error)
	}

	if res.RowsAffected == 0 {
		var count int64
		if err := r.db.WithContext(ctx).
			Model(&projectmodel.Project{}).
			Where("id = ?", id).
			Count(&count).Error; err != nil {
			return database.MapGormError(err)
		}
		if count == 0 {
			return database.ErrNotFound
		}
		return database.ErrOptimisticLockConflict
	}

	return nil
}
