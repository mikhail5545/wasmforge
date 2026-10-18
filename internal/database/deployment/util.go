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
		db = db.Where("deployments.id IN ?", f.IDs)
	}
	if len(f.AppIDs) > 0 {
		db = db.Where("deployments.app_id IN ?", f.AppIDs)
	}
	if len(f.RouteIDs) > 0 {
		db = db.Where("deployments.route_id IN ?", f.RouteIDs)
	}
	if len(f.AppVersionIDs) > 0 {
		db = db.Where("deployments.app_version_id IN ?", f.AppVersionIDs)
	}
	if len(f.ExecutionPhases) > 0 {
		db = db.Where("deployments.execution_phase IN ?", f.ExecutionPhases)
	}
	if len(f.FailurePolicies) > 0 {
		db = db.Where("deployments.failure_policy IN ?", f.FailurePolicies)
	}
	if f.Enabled != nil {
		db = db.Where("deployments.enabled = ?", *f.Enabled)
	}
	return db
}

func applyRequiredJoins(db *gorm.DB, f *filter) *gorm.DB {
	if len(f.ProjectSlugs) > 0 || len(f.ProjectIDs) > 0 {
		db = db.
			Joins("JOIN apps ON deployments.app_id = apps.id").
			Joins("JOIN projects ON apps.project_id = projects.id")
	}
	return db
}

func applyJoinFilters(db *gorm.DB, f *filter) *gorm.DB {
	if len(f.ProjectSlugs) > 0 {
		db = db.Where("projects.slug IN ?", f.ProjectSlugs)
	}
	if len(f.ProjectIDs) > 0 {
		db = db.Where("projects.id IN ?", f.ProjectIDs)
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
