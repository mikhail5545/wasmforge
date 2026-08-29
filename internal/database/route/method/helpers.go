/*
 * Copyright (c) 2026. Mikhail Kulik.
 *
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

package method

import (
	"context"
	"fmt"

	"github.com/mikhail5545/wasmforge/internal/database"
	methodmodel "github.com/mikhail5545/wasmforge/internal/models/route/method"
)

func (r *repository) get(ctx context.Context, f *filter) (*methodmodel.RouteMethod, error) {
	if !f.hasIdentifiersForGet() {
		return nil, fmt.Errorf("not enough identifiers for get")
	}

	var method methodmodel.RouteMethod

	db := r.db.WithContext(ctx).Model(&method)
	db = applyFilters(db, f)

	if err := db.First(&method).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return &method, nil
}

func (r *repository) list(ctx context.Context, f *filter) ([]*methodmodel.RouteMethod, error) {
	if !f.hasAnyID() {
		return nil, fmt.Errorf("not enough identifiers for list")
	}

	var methods []*methodmodel.RouteMethod
	db := r.db.WithContext(ctx).Model(&methods)
	db = applyFilters(db, f)

	if err := db.Find(&methods).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return methods, nil
}

func (r *repository) delete(ctx context.Context, f *filter) error {
	if !f.ForceBatch && !f.hasSingleID() {
		return fmt.Errorf("exactly one identifying filter must be specified")
	}
	if f.ForceBatch && !f.hasAnyID() {
		return fmt.Errorf("at least one identifying filter must be specified for batch operations")
	}

	db := r.db.WithContext(ctx).Model(&methodmodel.RouteMethod{})
	db = applyFilters(db, f)

	if err := db.Delete(&methodmodel.RouteMethod{}).Error; err != nil {
		return database.MapGormError(err)
	}
	return nil
}
