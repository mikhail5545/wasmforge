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
	"context"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	"gorm.io/gorm"
)

//go:generate mockgen -destination=../../mocks/database/app/repository.go -package=app . Repository

type Repository interface {
	DB() *gorm.DB
	WithTx(databased database.Databased) Repository
	Transaction(ctx context.Context, fn func(Repository) error) error
	Get(ctx context.Context, opt ...FilterOption) (*appmodel.App, error)
	List(ctx context.Context, opt ...FilterOption) ([]*appmodel.App, string, error)
	UnpaginatedList(ctx context.Context, opt ...FilterOption) ([]*appmodel.App, error)
	Count(ctx context.Context, opt ...FilterOption) (int64, error)
	Create(ctx context.Context, apps ...*appmodel.App) error
	Archive(ctx context.Context, id uuid.UUID, version int64) error
	Restore(ctx context.Context, id uuid.UUID, version int64) error
	Delete(ctx context.Context, id uuid.UUID, version int64) error
	BatchArchive(ctx context.Context, opt ...FilterOption) (int64, error)
	Update(ctx context.Context, fields []string, model *appmodel.App, id uuid.UUID, version int64) error
	BatchRestore(ctx context.Context, opt ...FilterOption) (int64, error)
	BatchDelete(ctx context.Context, opt ...FilterOption) (int64, error)
}

type repository struct {
	db *gorm.DB
}

func New(db *gorm.DB) Repository {
	return &repository{
		db: db,
	}
}

func (r *repository) DB() *gorm.DB {
	return r.db
}

func (r *repository) WithTx(databased database.Databased) Repository {
	return New(databased.DB())
}

func (r *repository) Transaction(ctx context.Context, fn func(Repository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(New(tx))
	})
}

func (r *repository) Get(ctx context.Context, opt ...FilterOption) (*appmodel.App, error) {
	return r.get(ctx, newFilter(opt...))
}

func (r *repository) List(ctx context.Context, opt ...FilterOption) ([]*appmodel.App, string, error) {
	return r.list(ctx, newFilter(opt...))
}

func (r *repository) UnpaginatedList(ctx context.Context, opt ...FilterOption) ([]*appmodel.App, error) {
	return r.unpaginatedList(ctx, newFilter(opt...))
}

func (r *repository) Count(ctx context.Context, opt ...FilterOption) (int64, error) {
	return r.count(ctx, newFilter(opt...))
}

func (r *repository) Create(ctx context.Context, apps ...*appmodel.App) error {
	return r.db.WithContext(ctx).Create(&apps).Error
}

func (r *repository) Archive(ctx context.Context, id uuid.UUID, version int64) error {
	return r.archive(ctx, id, version)
}

func (r *repository) Restore(ctx context.Context, id uuid.UUID, version int64) error {
	return r.restore(ctx, id, version)
}

func (r *repository) Delete(ctx context.Context, id uuid.UUID, version int64) error {
	return r.delete(ctx, id, version)
}

func (r *repository) Update(ctx context.Context, fields []string, model *appmodel.App, id uuid.UUID, version int64) error {
	if len(fields) == 0 {
		return nil
	}

	model.Version += 1
	fields = append(fields, "version")

	res := r.db.WithContext(ctx).
		Model(&appmodel.App{}).
		Where("id = ? AND version = ?", id, version).
		Select(fields).
		Updates(model)

	if res.Error != nil {
		return database.MapGormError(res.Error)
	}
	if res.RowsAffected == 0 {
		var count int64
		if err := r.db.WithContext(ctx).Model(&appmodel.App{}).Where("id = ?", id).Count(&count).Error; err != nil {
			return database.MapGormError(err)
		}
		if count == 0 {
			return database.ErrNotFound
		}
		return database.ErrOptimisticLockConflict
	}
	return nil
}

func (r *repository) BatchArchive(ctx context.Context, opt ...FilterOption) (int64, error) {
	return r.batchArchive(ctx, newFilter(opt...))
}

func (r *repository) BatchRestore(ctx context.Context, opt ...FilterOption) (int64, error) {
	return r.batchRestore(ctx, newFilter(opt...))
}

func (r *repository) BatchDelete(ctx context.Context, opt ...FilterOption) (int64, error) {
	return r.batchDelete(ctx, newFilter(opt...))
}
