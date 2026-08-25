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
	revisionmodel "github.com/mikhail5545/wasmforge/internal/models/deployment/revision"
	"gorm.io/gorm"
)

func applyFilters(db *gorm.DB, f *filter) *gorm.DB {
	if len(f.IDs) > 0 {
		db = db.Where("id IN ?", f.IDs)
	}
	if len(f.DeploymentIDs) > 0 {
		db = db.Where("deployment_id IN ?", f.DeploymentIDs)
	}
	if len(f.Actions) > 0 {
		db = db.Where("action IN ?", f.Actions)
	}
	if len(f.Numbers) > 0 {
		db = db.Where("number IN ?", f.Numbers)
	}
	return db
}

func getCursorValue(r *revisionmodel.DeploymentRevision, field revisionmodel.OrderField) any {
	switch field {
	case revisionmodel.OrderFieldCreatedAt:
		return r.CreatedAt
	case revisionmodel.OrderFieldAction:
		return r.Action
	case revisionmodel.OrderFieldNumber:
		fallthrough
	default:
		return r.Number
	}
}
