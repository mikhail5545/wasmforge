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

package material

import (
	"strings"

	materialmodel "github.com/mikhail5545/wasmforge/internal/models/storage/crypto/material"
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
		db = db.Where("crypto_materials.id IN ?", filter.IDs)
	}
	if len(filter.KeyIDs) > 0 {
		db = db.Where("crypto_materials.key_id IS NOT NULL AND crypto_materials.key_id IN ?", filter.KeyIDs)
	}
	if len(filter.ProjectIDs) > 0 {
		db = db.Where("crypto_materials.project_id IN ?", filter.ProjectIDs)
	}
	if len(filter.Kinds) > 0 {
		db = db.Where("crypto_materials.kind IN ?", filter.Kinds)
	}
	if filter.Encrypted != nil {
		db = db.Where("crypto_materials.encrypted = ?", *filter.Encrypted)
	}
	if filter.HasPrivateMaterial != nil {
		db = db.Where("crypto_materials.has_private_material = ?", *filter.HasPrivateMaterial)
	}
	if len(filter.ProjectSlugs) > 0 {
		db = db.Joins("JOIN projects ON projects.id = crypto_materials.project_id").Where("projects.slug IN ?", filter.ProjectSlugs)
	}
	return db
}

func applySearch(db *gorm.DB, filter *filter, escaper *strings.Replacer) *gorm.DB {
	if filter.Search == "" {
		return db
	}
	pattern := stringsutil.ContainsPattern(filter.Search, escaper)

	return db.Where(
		"(crypto_materials.name LIKE ? ESCAPE '!' OR crypto_materials.key_id LIKE ? ESCAPE '!')",
		pattern,
		pattern,
	)
}

func getCursorVal(material *materialmodel.CryptoMaterial, field materialmodel.OrderField) any {
	switch field {
	case materialmodel.OrderFieldKind:
		return material.Kind
	case materialmodel.OrderFieldName:
		return material.Name
	case materialmodel.OrderFieldUpdatedAt:
		return material.UpdatedAt
	case materialmodel.OrderFieldCreatedAt:
		fallthrough
	default:
		return material.CreatedAt
	}
}
