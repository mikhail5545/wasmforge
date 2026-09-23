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

package object

import (
	objectmodel "github.com/mikhail5545/wasmforge/internal/models/storage/object"
	"gorm.io/gorm"
)

func applyFilters(db *gorm.DB, f *filter) *gorm.DB {
	if len(f.IDs) > 0 {
		db = db.Where("id IN ?", f.IDs)
	}
	if len(f.ProjectIDs) > 0 {
		db = db.Where("project_id IN ?", f.ProjectIDs)
	}
	if f.ObjectRef != nil {
		db = db.Where("bucket = ? AND key = ?", f.ObjectRef.Bucket, f.ObjectRef.Key)
	}
	if len(f.Statuses) > 0 {
		db = db.Where("status IN ?", f.Statuses)
	}
	if len(f.ProjectSlugs) > 0 {
		db = db.Joins("JOIN projects ON projects.id = objects.project_id").
			Where("projects.slug IN ?", f.ProjectSlugs)
	}
	return db
}

func getCursorValue(obj *objectmodel.ArtifactObject, field objectmodel.OrderField) any {
	switch field {
	case objectmodel.OrderFieldStatus:
		return obj.Status
	case objectmodel.OrderFieldSizeBytes:
		return obj.SizeBytes
	case objectmodel.OrderFieldCreatedAt:
		fallthrough
	default:
		return obj.CreatedAt
	}
}
