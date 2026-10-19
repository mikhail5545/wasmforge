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

package app

import (
	"slices"
	"strings"

	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	stringsutil "github.com/mikhail5545/wasmforge/internal/util/strings"
	"gorm.io/gorm"
)

func applyStatuses(db *gorm.DB, f *filter) *gorm.DB {
	if len(f.Statuses) == 0 {
		return db
	}
	if slices.Contains(f.Statuses, appmodel.StatusArchived) {
		db = db.Unscoped()
	}
	return db.Where("apps.status IN ?", f.Statuses)
}

func applyFilters(db *gorm.DB, f *filter) *gorm.DB {
	if len(f.IDs) > 0 {
		db = db.Where("apps.id IN ?", f.IDs)
	}
	if len(f.Slugs) > 0 {
		db = db.Where("apps.slug IN ?", f.Slugs)
	}
	if len(f.Types) > 0 {
		db = db.Where("apps.type IN ?", f.Types)
	}
	if len(f.ProjectIDs) > 0 {
		db = db.Where("apps.project_id IN ?", f.ProjectIDs)
	}
	if len(f.ProjectSlugs) > 0 {
		db = db.Joins("JOIN projects ON apps.project_id = projects.id").Where("projects.slug IN ?", f.ProjectSlugs)
	}
	return db
}

func applySearch(db *gorm.DB, f *filter, escaper *strings.Replacer) *gorm.DB {
	if f.Search == "" {
		return db
	}
	pattern := stringsutil.ContainsPattern(f.Search, escaper)

	db = db.Where(
		"(apps.slug LIKE ? ESCAPE '!' OR apps.name LIKE ? ESCAPE '!')",
		pattern,
		pattern,
	)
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
