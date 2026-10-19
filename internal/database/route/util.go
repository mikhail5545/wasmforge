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

package route

import (
	"strings"

	routemodel "github.com/mikhail5545/wasmforge/internal/models/route"
	stringsutil "github.com/mikhail5545/wasmforge/internal/util/strings"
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

func applyFilters(db *gorm.DB, filter *filter) *gorm.DB {
	if len(filter.IDs) > 0 {
		db = db.Where("routes.id IN ?", filter.IDs)
	}
	if len(filter.Paths) > 0 {
		db = db.Where("routes.path IN ?", filter.Paths)
	}
	if len(filter.TargetURLs) > 0 {
		db = db.Where("routes.target_url IN ?", filter.TargetURLs)
	}
	if filter.Enabled != nil {
		db = db.Where("routes.enabled = ?", *filter.Enabled)
	}
	return db
}

func applySearch(db *gorm.DB, filter *filter, escaper *strings.Replacer) *gorm.DB {
	if filter.Search == "" {
		return db
	}
	pattern := stringsutil.ContainsPattern(filter.Search, escaper)

	return db.Where(
		"(routes.path LIKE ? ESCAPE '!' OR routes.target_url LIKE ? ESCAPE '!')",
		pattern,
		pattern,
	)
}

func getCursorValue(route *routemodel.Route, field routemodel.OrderField) any {
	switch field {
	case routemodel.OrderFieldPath:
		return route.Path
	case routemodel.OrderFieldTargetURL:
		return route.TargetURL
	case routemodel.OrderFieldEnabled:
		return route.Enabled
	case routemodel.OrderFieldUpdatedAt:
		return route.UpdatedAt
	case routemodel.OrderFieldCreatedAt:
		fallthrough
	default:
		return route.CreatedAt
	}
}
