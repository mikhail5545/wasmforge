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
	"context"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	projectmodel "github.com/mikhail5545/wasmforge/internal/models/project"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Repository interface {
	DB() *gorm.DB
	WithTx(databased database.Databased) Repository
	Transaction(ctx context.Context, fn func(Repository) error) error
	Get(ctx context.Context, opt ...FilterOption) (*projectmodel.Project, error)
	List(ctx context.Context, opt ...FilterOption) ([]*projectmodel.Project, string, error)
	UnpaginatedList(ctx context.Context, opt ...FilterOption) ([]*projectmodel.Project, error)
	Count(ctx context.Context, opt ...FilterOption) (int64, error)
	Create(ctx context.Context, project *projectmodel.Project) error
	Update(ctx context.Context, fields []string, model *projectmodel.Project, id uuid.UUID) error
	Archive(ctx context.Context, opt ...FilterOption) error
	Restore(ctx context.Context, opt ...FilterOption) error
	Delete(ctx context.Context, opt ...FilterOption) error
	LockForUpdate(ctx context.Context, id uuid.UUID) (*projectmodel.Project, error)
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

func (r *repository) Get(ctx context.Context, opt ...FilterOption) (*projectmodel.Project, error) {
	return r.get(ctx, newFilter(opt...))
}

func (r *repository) List(ctx context.Context, opt ...FilterOption) ([]*projectmodel.Project, string, error) {
	return r.list(ctx, newFilter(opt...))
}

func (r *repository) UnpaginatedList(ctx context.Context, opt ...FilterOption) ([]*projectmodel.Project, error) {
	return r.unpaginatedList(ctx, newFilter(opt...))
}

func (r *repository) Count(ctx context.Context, opt ...FilterOption) (int64, error) {
	return r.count(ctx, newFilter(opt...))
}

func (r *repository) Create(ctx context.Context, project *projectmodel.Project) error {
	if err := r.db.WithContext(ctx).Create(project).Error; err != nil {
		return database.MapGormError(err)
	}
	return nil
}

func (r *repository) Update(ctx context.Context, fields []string, model *projectmodel.Project, id uuid.UUID) error {
	if len(fields) == 0 {
		return nil
	}

	db := r.db.WithContext(ctx).
		Model(&projectmodel.Project{}).
		Where("id = ?", id).
		Select(fields)

	if err := db.Updates(model).Error; err != nil {
		return database.MapGormError(err)
	}
	return nil
}

func (r *repository) Archive(ctx context.Context, opt ...FilterOption) error {
	return r.archive(ctx, newFilter(opt...))
}

func (r *repository) Restore(ctx context.Context, opt ...FilterOption) error {
	return r.restore(ctx, newFilter(opt...))
}

func (r *repository) Delete(ctx context.Context, opt ...FilterOption) error {
	return r.delete(ctx, newFilter(opt...))
}

func (r *repository) LockForUpdate(ctx context.Context, id uuid.UUID) (*projectmodel.Project, error) {
	var project projectmodel.Project

	db := r.db.WithContext(ctx).
		Unscoped().
		Model(&projectmodel.Project{}).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ?", id)

	if err := db.First(&project).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return &project, nil
}
