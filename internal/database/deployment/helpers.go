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

package deployment

import (
	"context"
	"fmt"

	"github.com/mikhail5545/wasmforge/internal/database"
	"github.com/mikhail5545/wasmforge/internal/database/pagination"
	"github.com/mikhail5545/wasmforge/internal/models/deployment"
)

func (r *repository) get(ctx context.Context, f *filter) (*deployment.Deployment, error) {
	if !f.hasSingleID() {
		return nil, fmt.Errorf("exactly one identifier must be provided")
	}

	db := r.db.WithContext(ctx).Model(&deployment.Deployment{})
	db = applyPreloads(db, f)
	db = applyFilters(db, f)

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

	db, err := pagination.ApplyCursor(db, pagination.ApplyCursorParams{
		PageSize:       f.PageSize,
		PageToken:      f.PageToken,
		TableName:      (&deployment.Deployment{}).TableName(),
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

func (r *repository) delete(ctx context.Context, f *filter) error {
	if !f.ForceBatch && !f.hasSingleID() {
		return fmt.Errorf("exactly one identifying filter must be specified")
	}
	if f.ForceBatch && !f.hasAnyID() {
		return fmt.Errorf("at least one identifying filter must be specified for batch operations")
	}

	db := r.db.WithContext(ctx).Model(&deployment.Deployment{})
	db = applyFilters(db, f)

	db = db.Where("enabled = ?", false).Delete(&deployment.Deployment{})
	if db.Error != nil {
		return database.MapGormError(db.Error)
	}

	if db.RowsAffected == 0 {
		return fmt.Errorf("no deployments were deleted; they may still be enabled")
	}

	return nil
}

func (r *repository) setEnabled(ctx context.Context, enabled bool, f *filter) error {
	if !f.ForceBatch && !f.hasSingleID() {
		return fmt.Errorf("exactly one identifying filter must be specified")
	}
	if f.ForceBatch && !f.hasAnyID() {
		return fmt.Errorf("at least one identifying filter must be specified for batch operations")
	}

	db := r.db.WithContext(ctx).Model(&deployment.Deployment{})
	db = applyFilters(db, f)

	db = db.Where("enabled <> ?", enabled)

	db = db.Update("enabled", enabled)
	if db.Error != nil {
		return database.MapGormError(db.Error)
	}

	if db.RowsAffected == 0 {
		return fmt.Errorf("no deployments were updated; they may already be in the desired state")
	}
	return nil
}
