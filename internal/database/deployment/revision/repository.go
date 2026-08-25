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

package revision

import (
	"context"

	"github.com/mikhail5545/wasmforge/internal/database"
	revisionmodel "github.com/mikhail5545/wasmforge/internal/models/deployment/revision"
	"gorm.io/gorm"
)

type Repository interface {
	DB() *gorm.DB
	WithTx(databased database.Databased) Repository
	Transaction(ctx context.Context, fn func(Repository) error) error
	Get(ctx context.Context, opt ...FilterOption) (*revisionmodel.DeploymentRevision, error)
	List(ctx context.Context, opt ...FilterOption) ([]*revisionmodel.DeploymentRevision, string, error)
	UnpaginatedList(ctx context.Context, opt ...FilterOption) ([]*revisionmodel.DeploymentRevision, error)
	Count(ctx context.Context, opt ...FilterOption) (int64, error)
}

type repository struct {
	db *gorm.DB
}

func New(db *gorm.DB) Repository {
	return &repository{db: db}
}

func (r *repository) DB() *gorm.DB {
	return r.db
}

func (r *repository) WithTx(databased database.Databased) Repository {
	return &repository{db: databased.DB()}
}

func (r *repository) Transaction(ctx context.Context, fn func(Repository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(New(tx))
	})
}

func (r *repository) Get(ctx context.Context, opt ...FilterOption) (*revisionmodel.DeploymentRevision, error) {
	return r.get(ctx, newFilter(opt...))
}

func (r *repository) List(ctx context.Context, opt ...FilterOption) ([]*revisionmodel.DeploymentRevision, string, error) {
	return r.list(ctx, newFilter(opt...))
}

func (r *repository) UnpaginatedList(ctx context.Context, opt ...FilterOption) ([]*revisionmodel.DeploymentRevision, error) {
	return r.unpaginatedList(ctx, newFilter(opt...))
}

func (r *repository) Count(ctx context.Context, opt ...FilterOption) (int64, error) {
	return r.count(ctx, newFilter(opt...))
}
