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

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	methodmodel "github.com/mikhail5545/wasmforge/internal/models/route/method"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

//go:generate mockgen -destination=../../../mocks/database/route/method/repository.go -package=method . Repository

type Repository interface {
	WithTx(databased database.Databased) Repository
	Transaction(ctx context.Context, fn func(Repository) error) error
	DB() *gorm.DB
	Get(ctx context.Context, opt ...FilterOption) (*methodmodel.RouteMethod, error)
	Create(ctx context.Context, methods ...*methodmodel.RouteMethod) error
	List(ctx context.Context, opt ...FilterOption) ([]*methodmodel.RouteMethod, error)
	Update(ctx context.Context, fields []string, method *methodmodel.RouteMethod, id uuid.UUID) error
	Delete(ctx context.Context, opt ...FilterOption) error
	LockForUpdate(ctx context.Context, id uuid.UUID) (*methodmodel.RouteMethod, error)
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

func (r *repository) Transaction(ctx context.Context, fn func(Repository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(New(tx))
	})
}

func (r *repository) WithTx(databased database.Databased) Repository {
	return &repository{db: databased.DB()}
}

func (r *repository) Get(ctx context.Context, opt ...FilterOption) (*methodmodel.RouteMethod, error) {
	return r.get(ctx, newFilter(opt...))
}

func (r *repository) Create(ctx context.Context, methods ...*methodmodel.RouteMethod) error {
	if err := r.db.WithContext(ctx).Create(&methods).Error; err != nil {
		return database.MapGormError(err)
	}
	return nil
}

func (r *repository) List(ctx context.Context, opt ...FilterOption) ([]*methodmodel.RouteMethod, error) {
	return r.list(ctx, newFilter(opt...))
}

func (r *repository) Update(ctx context.Context, fields []string, method *methodmodel.RouteMethod, id uuid.UUID) error {
	if len(fields) == 0 {
		return nil
	}

	db := r.db.WithContext(ctx).
		Model(&methodmodel.RouteMethod{}).
		Where("id = ?", id).
		Select(fields)

	if err := db.Updates(method).Error; err != nil {
		return database.MapGormError(err)
	}

	return nil
}

func (r *repository) Delete(ctx context.Context, opt ...FilterOption) error {
	return r.delete(ctx, newFilter(opt...))
}

func (r *repository) LockForUpdate(ctx context.Context, id uuid.UUID) (*methodmodel.RouteMethod, error) {
	var method methodmodel.RouteMethod

	db := r.db.WithContext(ctx).
		Model(&method).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ?", id)

	if err := db.First(&method).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return &method, nil
}
