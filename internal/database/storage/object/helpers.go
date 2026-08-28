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
	"context"
	"fmt"

	"github.com/mikhail5545/wasmforge/internal/database"
	"github.com/mikhail5545/wasmforge/internal/database/pagination"
	objectmodel "github.com/mikhail5545/wasmforge/internal/models/storage/object"
)

func (r *repository) get(ctx context.Context, f *filter) (*objectmodel.ArtifactObject, error) {
	if !f.hasSingleID() {
		return nil, fmt.Errorf("exactly one identifier must be provided")
	}

	db := r.db.WithContext(ctx).Model(&objectmodel.ArtifactObject{})
	db = applyFilters(db, f)

	var obj objectmodel.ArtifactObject
	if err := db.First(&obj).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return &obj, nil
}

func (r *repository) list(ctx context.Context, f *filter) ([]*objectmodel.ArtifactObject, string, error) {
	db := r.db.WithContext(ctx).Model(&objectmodel.ArtifactObject{})
	db = applyFilters(db, f)
	db, err := pagination.ApplyCursor(db, pagination.ApplyCursorParams{
		PageSize:       f.PageSize,
		PageToken:      f.PageToken,
		OrderField:     f.OrderField.String(),
		OrderDirection: f.OrderDirection,
		TableName:      (&objectmodel.ArtifactObject{}).TableName(),
	})
	if err != nil {
		return nil, "", err
	}

	var objects []*objectmodel.ArtifactObject
	if err := db.Find(&objects).Error; err != nil {
		return nil, "", database.MapGormError(err)
	}

	var nextPageToken string
	if len(objects) == f.PageSize+1 {
		last := objects[f.PageSize-1]
		nextPageToken = pagination.EncodePageToken(getCursorValue(last, f.OrderField), last.ID)
		objects = objects[:f.PageSize]
	}
	return objects, nextPageToken, nil
}

func (r *repository) unpaginatedList(ctx context.Context, f *filter) ([]*objectmodel.ArtifactObject, error) {
	if !f.hasAnyID() {
		return nil, fmt.Errorf("at least one identifier must be provided")
	}

	db := r.db.WithContext(ctx).Model(&objectmodel.ArtifactObject{})
	db = applyFilters(db, f)

	var objects []*objectmodel.ArtifactObject
	if err := db.Find(&objects).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return objects, nil
}

func (r *repository) count(ctx context.Context, f *filter) (int64, error) {
	db := r.db.WithContext(ctx).Model(&objectmodel.ArtifactObject{})
	db = applyFilters(db, f)

	var count int64
	if err := db.Count(&count).Error; err != nil {
		return 0, database.MapGormError(err)
	}
	return count, nil
}

func (r *repository) setStatus(ctx context.Context, f *filter, status objectmodel.Status) error {
	if !f.ForceBatch && !f.hasSingleID() {
		return fmt.Errorf("exactly one identifying filter must be specified")
	}
	if f.ForceBatch && !f.hasAnyID() {
		return fmt.Errorf("at least one identifying filter must be specified for batch operations")
	}

	db := r.db.WithContext(ctx).Model(&objectmodel.ArtifactObject{})
	db = applyFilters(db, f)

	result := db.Where("status <> ?", status).Update("status", status)
	if result.Error != nil {
		return database.MapGormError(result.Error)
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("no object were updated, possibly because they already have the desired status")
	}
	return nil
}

func (r *repository) delete(ctx context.Context, f *filter) error {
	if !f.ForceBatch && !f.hasSingleID() {
		return fmt.Errorf("exactly one identifying filter must be specified")
	}
	if f.ForceBatch && !f.hasAnyID() {
		return fmt.Errorf("at least one identifying filter must be specified for batch operations")
	}

	db := r.db.WithContext(ctx).Model(&objectmodel.ArtifactObject{})
	db = applyFilters(db, f)

	result := db.Delete(&objectmodel.ArtifactObject{})
	if result.Error != nil {
		return database.MapGormError(result.Error)
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("no object were deleted, possibly because they do not exist")
	}
	return nil
}
