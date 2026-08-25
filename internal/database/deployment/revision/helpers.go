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
	"fmt"

	"github.com/mikhail5545/wasmforge/internal/database"
	"github.com/mikhail5545/wasmforge/internal/database/pagination"
	revisionmodel "github.com/mikhail5545/wasmforge/internal/models/deployment/revision"
)

func (r *repository) get(ctx context.Context, f *filter) (*revisionmodel.DeploymentRevision, error) {
	if !f.hasUniqueIdentifier() {
		return nil, fmt.Errorf("exactly one identifier must be provided")
	}

	db := r.db.WithContext(ctx).Model(&revisionmodel.DeploymentRevision{})
	db = applyFilters(db, f)

	var rev revisionmodel.DeploymentRevision
	if err := db.First(&rev).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return &rev, nil
}

func (r *repository) list(ctx context.Context, f *filter) ([]*revisionmodel.DeploymentRevision, string, error) {
	db := r.db.WithContext(ctx).Model(&revisionmodel.DeploymentRevision{})
	db = applyFilters(db, f)

	db, err := pagination.ApplyCursor(db, pagination.ApplyCursorParams{
		PageSize:       f.PageSize,
		PageToken:      f.PageToken,
		TableName:      (&revisionmodel.DeploymentRevision{}).TableName(),
		OrderField:     f.OrderField.String(),
		OrderDirection: f.OrderDirection,
	})
	if err != nil {
		return nil, "", err
	}

	var revisions []*revisionmodel.DeploymentRevision
	if err := db.Find(&revisions).Error; err != nil {
		return nil, "", database.MapGormError(err)
	}

	var nextPageToken string
	if len(revisions) == f.PageSize+1 {
		last := revisions[f.PageSize-1]
		nextPageToken = pagination.EncodePageToken(getCursorValue(last, f.OrderField), last.ID)
		revisions = revisions[:f.PageSize]
	}
	return revisions, nextPageToken, nil
}

func (r *repository) unpaginatedList(ctx context.Context, f *filter) ([]*revisionmodel.DeploymentRevision, error) {
	if !f.hasSingleID() {
		return nil, fmt.Errorf("at least one identifier must be provided")
	}

	db := r.db.WithContext(ctx).Model(&revisionmodel.DeploymentRevision{})
	db = applyFilters(db, f)

	var revisions []*revisionmodel.DeploymentRevision
	if err := db.Find(&revisions).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return revisions, nil
}

func (r *repository) count(ctx context.Context, f *filter) (int64, error) {
	db := r.db.WithContext(ctx).Model(&revisionmodel.DeploymentRevision{})
	db = applyFilters(db, f)

	var count int64
	if err := db.Count(&count).Error; err != nil {
		return 0, database.MapGormError(err)
	}
	return count, nil
}
