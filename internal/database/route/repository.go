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

package route

import (
	"context"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	routemodel "github.com/mikhail5545/wasmforge/internal/models/route"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

//go:generate mockgen -destination=../../mocks/database/route/repository.go -package=route . Repository

type (
	Repository interface {
		DB() *gorm.DB
		WithTx(databased database.Databased) Repository
		Transaction(ctx context.Context, fn func(Repository) error) error
		Get(ctx context.Context, opt ...FilterOption) (*routemodel.Route, error)
		List(ctx context.Context, opt ...FilterOption) ([]*routemodel.Route, string, error)
		UnpaginatedList(ctx context.Context, opt ...FilterOption) ([]*routemodel.Route, error)
		Create(ctx context.Context, route *routemodel.Route) error
		Update(ctx context.Context, fields []string, route *routemodel.Route, id uuid.UUID, version int64) error
		Delete(ctx context.Context, id uuid.UUID, version int64) error
		BatchDelete(ctx context.Context, opt ...FilterOption) (int64, error)
		Enable(ctx context.Context, id uuid.UUID, version int64) error
		Disable(ctx context.Context, id uuid.UUID, version int64) error
		BatchEnable(ctx context.Context, opt ...FilterOption) (int64, error)
		BatchDisable(ctx context.Context, opt ...FilterOption) (int64, error)
		GetAuthConfig(ctx context.Context, routeID uuid.UUID) (*routemodel.AuthConfig, error)
		UpsertAuthConfig(ctx context.Context, config *routemodel.AuthConfig) error
	}

	repository struct {
		db *gorm.DB
	}
)

type Preload string

const (
	PreloadMethods    Preload = "Methods"
	PreloadAuthConfig Preload = "AuthConfig"
)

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

func (r *repository) Get(ctx context.Context, opt ...FilterOption) (*routemodel.Route, error) {
	return r.get(ctx, newFilter(opt...))
}

func (r *repository) List(ctx context.Context, opt ...FilterOption) ([]*routemodel.Route, string, error) {
	return r.list(ctx, newFilter(opt...))
}

func (r *repository) UnpaginatedList(ctx context.Context, opt ...FilterOption) ([]*routemodel.Route, error) {
	return r.unpaginatedList(ctx, newFilter(opt...))
}

func (r *repository) Create(ctx context.Context, route *routemodel.Route) error {
	if err := r.db.WithContext(ctx).Create(route).Error; err != nil {
		return database.MapGormError(err)
	}
	return nil
}

func (r *repository) Update(ctx context.Context, fields []string, route *routemodel.Route, id uuid.UUID, version int64) error {
	if len(fields) == 0 {
		return nil
	}

	route.Version += 1
	fields = append(fields, "version")

	res := r.db.WithContext(ctx).
		Model(&routemodel.Route{}).
		Where("id = ? AND version = ?", id, version).
		Select(fields).
		Updates(route)

	if res.Error != nil {
		return database.MapGormError(res.Error)
	}

	if res.RowsAffected == 0 {
		var count int64
		if err := r.db.WithContext(ctx).Model(&routemodel.Route{}).Where("id = ?", id).Count(&count).Error; err != nil {
			return database.MapGormError(err)
		}
		if count == 0 {
			return database.ErrNotFound
		}
		return database.ErrOptimisticLockConflict
	}

	return nil
}

func (r *repository) Delete(ctx context.Context, id uuid.UUID, version int64) error {
	return r.delete(ctx, id, version)
}

func (r *repository) BatchDelete(ctx context.Context, opt ...FilterOption) (int64, error) {
	return r.batchDelete(ctx, newFilter(opt...))
}

func (r *repository) Enable(ctx context.Context, id uuid.UUID, version int64) error {
	return r.setEnabled(ctx, id, version, true)
}

func (r *repository) BatchEnable(ctx context.Context, opt ...FilterOption) (int64, error) {
	return r.batchSetEnabled(ctx, newFilter(opt...), true)
}

func (r *repository) Disable(ctx context.Context, id uuid.UUID, version int64) error {
	return r.setEnabled(ctx, id, version, false)
}

func (r *repository) BatchDisable(ctx context.Context, opt ...FilterOption) (int64, error) {
	return r.batchSetEnabled(ctx, newFilter(opt...), false)
}

func (r *repository) GetAuthConfig(ctx context.Context, routeID uuid.UUID) (*routemodel.AuthConfig, error) {
	var config *routemodel.AuthConfig

	if err := r.db.WithContext(ctx).
		Model(&routemodel.AuthConfig{}).
		Preload("Validation").
		Preload("Issuance").
		Where("route_id = ?", routeID).
		First(&config).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return config, nil
}

func (r *repository) UpsertAuthConfig(ctx context.Context, config *routemodel.AuthConfig) error {
	err := r.db.WithContext(ctx).
		Model(&routemodel.AuthConfig{}).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{
				{Name: "route_id"},
			},
			DoUpdates: clause.AssignmentColumns([]string{
				"updated_at",
				"enabled",
				"validate_tokens",
				"issue_tokens",
				"key_backend_type",
				"jwks_url",
				"jwks_cache_ttl_seconds",
				"token_audience",
				"token_issuer",
				"token_ttl_seconds",
				"claims_mapping",
				"required_claims",
				"allowed_algorithms",
				"metadata",
			}),
		}).
		Create(config).Error

	if err != nil {
		return database.MapGormError(err)
	}
	return nil
}
