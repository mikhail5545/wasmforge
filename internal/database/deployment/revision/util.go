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

package revision

import (
	revisionmodel "github.com/mikhail5545/wasmforge/internal/models/deployment/revision"
	"gorm.io/gorm"
)

func applyFilters(db *gorm.DB, f *filter) *gorm.DB {
	if len(f.IDs) > 0 {
		db = db.Where("deployment_revisions.id IN ?", f.IDs)
	}
	if len(f.DeploymentIDs) > 0 {
		db = db.Where("deployment_revisions.deployment_id IN ?", f.DeploymentIDs)
	}
	if len(f.Actions) > 0 {
		db = db.Where("deployment_revisions.action IN ?", f.Actions)
	}
	if len(f.Numbers) > 0 {
		db = db.Where("deployment_revisions.number IN ?", f.Numbers)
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
