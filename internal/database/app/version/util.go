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
		db = db.Where("id IN ?", f.IDs)
	}
	if len(f.AppIDs) > 0 {
		db = db.Where("app_id IN ?", f.AppIDs)
	}
	if len(f.Versions) > 0 {
		db = db.Where("version IN ?", f.Versions)
	}
	return db
}

func applyRequiredJoins(db *gorm.DB, f *filter) *gorm.DB {
	if len(f.ArtifactObjectIDs) > 0 || len(f.Kinds) > 0 || len(f.Entrypoints) > 0 {
		db = db.Joins("JOIN app_version_artifacts ON app_versions.id = app_version_artifacts.app_version_id")
	}
	if len(f.ProjectIDs) > 0 {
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
