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

package project

import (
	"slices"
	"strings"

	projectmodel "github.com/mikhail5545/wasmforge/internal/models/project"
	stringsutil "github.com/mikhail5545/wasmforge/internal/util/strings"
	"gorm.io/gorm"
)

func applyStatusFilters(db *gorm.DB, f *filter) *gorm.DB {
	if len(f.Statuses) == 0 {
		return db
	}
	if slices.Contains(f.Statuses, projectmodel.StatusArchived) {
		db = db.Unscoped()
	}
	return db.Model(&projectmodel.Project{}).Where("projects.status IN ?", f.Statuses)
}

func applyFilters(db *gorm.DB, f *filter) *gorm.DB {
	if len(f.IDs) > 0 {
		db = db.Where("projects.id IN ?", f.IDs)
	}
	if len(f.Slugs) > 0 {
		db = db.Where("projects.slug IN ?", f.Slugs)
	}
	return db
}

func applySearch(db *gorm.DB, f *filter, escaper *strings.Replacer) *gorm.DB {
	if f.Search == "" {
		return db
	}
	pattern := stringsutil.ContainsPattern(f.Search, escaper)

	return db.Where(
		"(projects.name LIKE ? ESCAPE '!' OR projects.slug LIKE ? ESCAPE '!')",
		pattern,
		pattern,
	)
}

func getCursorValue(project *projectmodel.Project, field projectmodel.OrderField) any {
	switch field {
	case projectmodel.OrderFieldName:
		return project.Name
	case projectmodel.OrderFieldUpdatedAt:
		return project.UpdatedAt
	case projectmodel.OrderFieldStatus:
		return project.Status
	case projectmodel.OrderFieldCreatedAt:
		fallthrough
	default:
		return project.CreatedAt
	}
}
