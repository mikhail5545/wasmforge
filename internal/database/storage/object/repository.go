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

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	objectmodel "github.com/mikhail5545/wasmforge/internal/models/storage/object"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Repository interface {
	DB() *gorm.DB
	WithTx(databased database.Databased) Repository
	Transaction(ctx context.Context, fn func(repository Repository) error) error
	Get(ctx context.Context, opt ...FilterOption) (*objectmodel.ArtifactObject, error)
	List(ctx context.Context, opt ...FilterOption) ([]*objectmodel.ArtifactObject, string, error)
	Count(ctx context.Context, opt ...FilterOption) (int64, error)
	UnpaginatedList(ctx context.Context, opt ...FilterOption) ([]*objectmodel.ArtifactObject, error)
	Create(ctx context.Context, objects ...*objectmodel.ArtifactObject) error
	SetStatus(ctx context.Context, status objectmodel.Status, opt ...FilterOption) error
	LockForUpdate(ctx context.Context, id uuid.UUID) (*objectmodel.ArtifactObject, error)
	Delete(ctx context.Context, opt ...FilterOption) error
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

func (r *repository) Transaction(ctx context.Context, fn func(repository Repository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(New(tx))
	})
}

func (r *repository) Get(ctx context.Context, opt ...FilterOption) (*objectmodel.ArtifactObject, error) {
	return r.get(ctx, newFilter(opt...))
}

func (r *repository) List(ctx context.Context, opt ...FilterOption) ([]*objectmodel.ArtifactObject, string, error) {
	return r.list(ctx, newFilter(opt...))
}

func (r *repository) Count(ctx context.Context, opt ...FilterOption) (int64, error) {
	return r.count(ctx, newFilter(opt...))
}

func (r *repository) UnpaginatedList(ctx context.Context, opt ...FilterOption) ([]*objectmodel.ArtifactObject, error) {
	return r.unpaginatedList(ctx, newFilter(opt...))
}

func (r *repository) Create(ctx context.Context, objects ...*objectmodel.ArtifactObject) error {
	if len(objects) == 0 {
		return nil
	}
	if err := r.db.WithContext(ctx).Create(&objects).Error; err != nil {
		return database.MapGormError(err)
	}
	return nil
}

func (r *repository) SetStatus(ctx context.Context, status objectmodel.Status, opt ...FilterOption) error {
	return r.setStatus(ctx, newFilter(opt...), status)
}

func (r *repository) LockForUpdate(ctx context.Context, id uuid.UUID) (*objectmodel.ArtifactObject, error) {
	var obj objectmodel.ArtifactObject

	db := r.db.WithContext(ctx).
		Model(&objectmodel.ArtifactObject{}).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ?", id)

	if err := db.First(&obj).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return &obj, nil
}

func (r *repository) Delete(ctx context.Context, opt ...FilterOption) error {
	return r.delete(ctx, newFilter(opt...))
}
