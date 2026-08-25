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
	"slices"

	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	"gorm.io/gorm"
)

func applyStatuses(db *gorm.DB, f *filter) *gorm.DB {
	if len(f.Statuses) == 0 {
		return db
	}
	if slices.Contains(f.Statuses, appmodel.StatusArchived) {
		db = db.Unscoped()
	}
	return db.Where("status IN ?", f.Statuses)
}

func applyFilters(db *gorm.DB, f *filter) *gorm.DB {
	if len(f.IDs) > 0 {
		db = db.Where("id IN ?", f.IDs)
	}
	if len(f.Slugs) > 0 {
		db = db.Where("slug IN ?", f.Slugs)
	}
	if len(f.Types) > 0 {
		db = db.Where("type IN ?", f.Types)
	}
	if len(f.ProjectIDs) > 0 {
		db = db.Where("project_id IN ?", f.ProjectIDs)
	}
	return db
}

func getCursorValue(app *appmodel.App, field appmodel.OrderField) any {
	switch field {
	case appmodel.OrderFieldType:
		return app.Type
	case appmodel.OrderFieldStatus:
		return app.Status
	case appmodel.OrderFieldName:
		return app.Name
	case appmodel.OrderFieldUpdatedAt:
		return app.UpdatedAt
	default:
		return app.CreatedAt
	}
}
