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
	"github.com/mikhail5545/wasmforge/internal/models/deployment"
	"gorm.io/gorm"
)

func applyPreloads(db *gorm.DB, f *filter) *gorm.DB {
	if len(f.Preloads) > 0 {
		for _, p := range f.Preloads {
			db = db.Preload(p.String())
		}
	}
	return db
}

func applyFilters(db *gorm.DB, f *filter) *gorm.DB {
	if len(f.IDs) > 0 {
		db = db.Where("id IN ?", f.IDs)
	}
	if len(f.AppIDs) > 0 {
		db = db.Where("app_id IN ?", f.AppIDs)
	}
	if len(f.RouteIDs) > 0 {
		db = db.Where("route_id IN ?", f.RouteIDs)
	}
	if len(f.AppVersionIDs) > 0 {
		db = db.Where("app_version_id IN ?", f.AppVersionIDs)
	}
	if len(f.ExecutionPhases) > 0 {
		db = db.Where("execution_phase IN ?", f.ExecutionPhases)
	}
	if len(f.FailurePolicies) > 0 {
		db = db.Where("failure_policy IN ?", f.FailurePolicies)
	}
	if f.Enabled != nil {
		db = db.Where("enabled = ?", *f.Enabled)
	}
	if len(f.ProjectIDs) > 0 {
		db = db.Joins("JOIN apps ON deployments.app_id = apps.id").Where("apps.project_id IN ?", f.ProjectIDs)
	}
	return db
}

func getCursorValue(d *deployment.Deployment, field deployment.OrderField) any {
	switch field {
	case deployment.OrderFieldCreatedAt:
		return d.CreatedAt
	case deployment.OrderFieldUpdatedAt:
		return d.UpdatedAt
	case deployment.OrderFieldEnabled:
		return d.Enabled
	case deployment.OrderFieldExecutionPhase:
		return d.ExecutionPhase
	case deployment.OrderFieldFailurePolicy:
		return d.FailurePolicy
	case deployment.OrderFieldOrder:
		fallthrough
	default:
		return d.Order
	}
}
