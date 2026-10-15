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

package version

import (
	versionmodel "github.com/mikhail5545/wasmforge/internal/models/app/version"
	"gorm.io/gorm"
)

func applyPreloads(db *gorm.DB, f *filter) *gorm.DB {
	if len(f.Preloads) == 0 {
		return db
	}

	for _, p := range f.Preloads {
		db = db.Preload(string(p))
	}
	return db
}

func applyFilters(db *gorm.DB, f *filter) *gorm.DB {
	if len(f.IDs) > 0 {
		db = db.Where("app_versions.id IN ?", f.IDs)
	}
	if len(f.AppIDs) > 0 {
		db = db.Where("app_versions.app_id IN ?", f.AppIDs)
	}
	if len(f.Versions) > 0 {
		db = db.Where("app_versions.version IN ?", f.Versions)
	}
	return db
}

func applyRequiredJoins(db *gorm.DB, f *filter) *gorm.DB {
	if len(f.ArtifactObjectIDs) > 0 || len(f.Kinds) > 0 || len(f.Entrypoints) > 0 {
		db = db.Joins("JOIN app_version_artifacts ON app_versions.id = app_version_artifacts.app_version_id")
	}
	if len(f.ProjectIDs) > 0 || len(f.AppSlugs) > 0 {
		db = db.Joins("JOIN apps ON app_versions.app_id = apps.id")
	}
	return db
}

func applyJoinFilters(db *gorm.DB, f *filter) *gorm.DB {
	if len(f.ArtifactObjectIDs) > 0 {
		db = db.Where("app_version_artifacts.artifact_object_id IN ?", f.ArtifactObjectIDs)
	}
	if len(f.Kinds) > 0 {
		db = db.Where("app_version_artifacts.kind IN ?", f.Kinds)
	}
	if len(f.Entrypoints) > 0 {
		db = db.Where("app_version_artifacts.entrypoint IN ?", f.Entrypoints)
	}
	if len(f.ProjectIDs) > 0 {
		db = db.Where("apps.project_id IN ?", f.ProjectIDs)
	}
	if len(f.AppSlugs) > 0 {
		db = db.Where("apps.slug IN ?", f.AppSlugs)
	}
	return db
}

func getCursorValue(v *versionmodel.AppVersion, field versionmodel.OrderField) any {
	switch field {
	case versionmodel.OrderFieldVersion:
		return v.Version
	case versionmodel.OrderFieldCreatedAt:
		return v.CreatedAt
	default:
		return v.Version
	}
}
