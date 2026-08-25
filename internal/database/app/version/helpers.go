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

package version

import (
	"context"

	"github.com/mikhail5545/wasmforge/internal/database"
	"github.com/mikhail5545/wasmforge/internal/database/pagination"
	versionmodel "github.com/mikhail5545/wasmforge/internal/models/app/version"
)

func (r *repository) get(ctx context.Context, f *filter) (*versionmodel.AppVersion, error) {
	var version versionmodel.AppVersion

	db := r.db.WithContext(ctx).Model(&versionmodel.AppVersion{})
	db = applyFilters(db, f)

	if err := db.First(&version).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return &version, nil
}

func (r *repository) list(ctx context.Context, f *filter) ([]*versionmodel.AppVersion, string, error) {
	db := r.db.WithContext(ctx).Model(&versionmodel.AppVersion{})
	db = applyFilters(db, f)

	db, err := pagination.ApplyCursor(db, pagination.ApplyCursorParams{
		PageSize:       f.PageSize,
		PageToken:      f.PageToken,
		OrderField:     f.OrderField.String(),
		OrderDirection: f.OrderDirection,
		TableName:      (&versionmodel.AppVersion{}).TableName(),
	})
	if err != nil {
		return nil, "", err
	}

	var versions []*versionmodel.AppVersion
	if err := db.Find(&versions).Error; err != nil {
		return nil, "", database.MapGormError(err)
	}

	var nextPageToken string
	if len(versions) == f.PageSize+1 {
		last := versions[f.PageSize-1]
		nextPageToken = pagination.EncodePageToken(getCursorValue(last, f.OrderField), last.ID)
		versions = versions[:f.PageSize]
	}
	return versions, nextPageToken, nil
}

func (r *repository) unpaginatedList(ctx context.Context, f *filter) ([]*versionmodel.AppVersion, error) {
	if !f.hasIdentifiers() {
		return []*versionmodel.AppVersion{}, nil
	}

	db := r.db.WithContext(ctx).Model(&versionmodel.AppVersion{})
	db = applyFilters(db, f)

	var versions []*versionmodel.AppVersion
	if err := db.Find(&versions).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return versions, nil
}
