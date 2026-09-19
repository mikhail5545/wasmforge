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
	"context"
	"fmt"

	"github.com/mikhail5545/wasmforge/internal/database"
	"github.com/mikhail5545/wasmforge/internal/database/pagination"
	revisionmodel "github.com/mikhail5545/wasmforge/internal/models/deployment/revision"
)

func (r *repository) get(ctx context.Context, f *filter) (*revisionmodel.DeploymentRevision, error) {
	if !f.hasUniqueIdentifier() {
		return nil, fmt.Errorf("exactly one identifier must be provided")
	}

	db := r.db.WithContext(ctx).Model(&revisionmodel.DeploymentRevision{})
	db = applyFilters(db, f)

	var rev revisionmodel.DeploymentRevision
	if err := db.First(&rev).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return &rev, nil
}

func (r *repository) list(ctx context.Context, f *filter) ([]*revisionmodel.DeploymentRevision, string, error) {
	db := r.db.WithContext(ctx).Model(&revisionmodel.DeploymentRevision{})
	db = applyFilters(db, f)

	db, err := pagination.ApplyCursor(db, pagination.ApplyCursorParams{
		PageSize:       f.PageSize,
		PageToken:      f.PageToken,
		TableName:      (&revisionmodel.DeploymentRevision{}).TableName(),
		OrderField:     f.OrderField.String(),
		OrderDirection: f.OrderDirection,
	})
	if err != nil {
		return nil, "", err
	}

	var revisions []*revisionmodel.DeploymentRevision
	if err := db.Find(&revisions).Error; err != nil {
		return nil, "", database.MapGormError(err)
	}

	var nextPageToken string
	if len(revisions) == f.PageSize+1 {
		last := revisions[f.PageSize-1]
		nextPageToken = pagination.EncodePageToken(getCursorValue(last, f.OrderField), last.ID)
		revisions = revisions[:f.PageSize]
	}
	return revisions, nextPageToken, nil
}

func (r *repository) unpaginatedList(ctx context.Context, f *filter) ([]*revisionmodel.DeploymentRevision, error) {
	if !f.hasSingleID() {
		return nil, fmt.Errorf("at least one identifier must be provided")
	}

	db := r.db.WithContext(ctx).Model(&revisionmodel.DeploymentRevision{})
	db = applyFilters(db, f)

	var revisions []*revisionmodel.DeploymentRevision
	if err := db.Find(&revisions).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return revisions, nil
}

func (r *repository) count(ctx context.Context, f *filter) (int64, error) {
	db := r.db.WithContext(ctx).Model(&revisionmodel.DeploymentRevision{})
	db = applyFilters(db, f)

	var count int64
	if err := db.Count(&count).Error; err != nil {
		return 0, database.MapGormError(err)
	}
	return count, nil
}
