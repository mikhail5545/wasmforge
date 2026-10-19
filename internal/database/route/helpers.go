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

package route

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	"github.com/mikhail5545/wasmforge/internal/database/pagination"
	routemodel "github.com/mikhail5545/wasmforge/internal/models/route"
	"gorm.io/gorm"
)

func (r *repository) get(ctx context.Context, f *filter) (*routemodel.Route, error) {
	if !f.hasSingleID() && !f.hasSinglePath() {
		return nil, fmt.Errorf("either ID or Path must be provided to get a single route")
	}

	var route routemodel.Route
	db := r.db.WithContext(ctx).Model(&routemodel.Route{})
	db = applyPreloads(db, f)
	db = applyFilters(db, f)

	if err := db.First(&route).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return &route, nil
}

func (r *repository) list(ctx context.Context, f *filter) ([]*routemodel.Route, string, error) {
	db := r.db.WithContext(ctx).Model(&routemodel.Route{})
	db = applyPreloads(db, f)
	db = applyFilters(db, f)
	db = applySearch(db, f, r.likeEscaper)

	db, err := pagination.ApplyCursor(db, pagination.ApplyCursorParams{
		PageSize:       f.PageSize,
		PageToken:      f.PageToken,
		OrderField:     f.OrderField.String(),
		OrderDirection: f.OrderDirection,
		TableName:      (&routemodel.Route{}).TableName(),
	})
	if err != nil {
		return nil, "", err
	}

	var routes []*routemodel.Route
	if err := db.Find(&routes).Error; err != nil {
		return nil, "", database.MapGormError(err)
	}

	var nextPageToken string
	if len(routes) == f.PageSize+1 {
		last := routes[f.PageSize-1]
		cursorVal := getCursorValue(last, f.OrderField)

		nextPageToken = pagination.EncodePageToken(cursorVal, last.ID)
		routes = routes[:f.PageSize]
	}
	return routes, nextPageToken, nil
}

func (r *repository) unpaginatedList(ctx context.Context, f *filter) ([]*routemodel.Route, error) {
	if !f.hasAnyID() {
		return []*routemodel.Route{}, nil
	}

	db := r.db.WithContext(ctx).Model(&routemodel.Route{})
	db = applyPreloads(db, f)
	db = applyFilters(db, f)

	var routes []*routemodel.Route
	if err := db.Find(&routes).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return routes, nil
}

func (r *repository) delete(ctx context.Context, id uuid.UUID, version int64) error {
	result := r.db.WithContext(ctx).
		Model(&routemodel.Route{}).
		Where("id = ? AND version = ?", id, version).
		Where("enabled = ?", false).
		Delete(&routemodel.Route{})
	if result.Error != nil {
		return database.MapGormError(result.Error)
	}

	if result.RowsAffected == 0 {
		var count int64
		if err := r.db.WithContext(ctx).Model(&routemodel.Route{}).Where("id = ?", id).Count(&count).Error; err != nil {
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

	db := r.db.WithContext(ctx).Model(&routemodel.Route{})
	db = applyFilters(db, f)

	result := db.Where("enabled = ?", false).Delete(&routemodel.Route{})
	if result.Error != nil {
		return 0, database.MapGormError(result.Error)
	}

	return result.RowsAffected, nil
}

func (r *repository) setEnabled(ctx context.Context, id uuid.UUID, version int64, enabled bool) error {
	result := r.db.WithContext(ctx).
		Model(&routemodel.Route{}).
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
		if err := r.db.WithContext(ctx).Model(&routemodel.Route{}).Where("id = ?", id).Count(&count).Error; err != nil {
			return database.MapGormError(err)
		}
		if count == 0 {
			return database.ErrNotFound
		}
		return database.ErrOptimisticLockConflict
	}
	return nil
}

func (r *repository) batchSetEnabled(ctx context.Context, f *filter, enabled bool) (int64, error) {
	if !f.hasAnyID() {
		return 0, fmt.Errorf("at least one identifying filter must be specified for batch operations")
	}

	db := r.db.WithContext(ctx).Model(&routemodel.Route{})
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
