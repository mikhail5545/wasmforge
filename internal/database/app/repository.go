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

package app

import (
	"context"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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
	// LockForUpdate locks an app record for update.
	// Only WithFields filter option is supported. Other filter options will be ignored.
	LockForUpdate(ctx context.Context, id uuid.UUID, opt ...FilterOption) (*appmodel.App, error)
	Update(ctx context.Context, fields []string, model *appmodel.App, id uuid.UUID, version int64) error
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

// LockForUpdate locks an app record for update.
// Only WithFields filter option is supported. Other filter options will be ignored.
func (r *repository) LockForUpdate(ctx context.Context, id uuid.UUID, opt ...FilterOption) (*appmodel.App, error) {
	f := newFilter(opt...)

	db := r.db.WithContext(ctx).
		Unscoped().
		Model(&appmodel.App{}).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ?", id)

	if len(f.Fields) > 0 {
		db = db.Select(f.Fields)
	}

	var app appmodel.App
	if err := db.First(&app).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return &app, nil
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
