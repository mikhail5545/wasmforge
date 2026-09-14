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

package stats

import (
	"context"
	"time"

	"github.com/mikhail5545/wasmforge/internal/database"
	statsmodel "github.com/mikhail5545/wasmforge/internal/models/proxy/stats"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

//go:generate mockgen -destination=../../../mocks/database/proxy/stats/repository.go -package=stats . Repository

type Repository interface {
	DB() *gorm.DB
	WithTx(databased database.Databased) Repository
	Transaction(ctx context.Context, fn func(Repository) error) error
	UpsertBatch(ctx context.Context, rows []*statsmodel.RequestStat) error
	ListWindow(ctx context.Context, scope statsmodel.Scope, routePath *string, from, to time.Time) ([]*statsmodel.RequestStat, error)
	PruneOlderThan(ctx context.Context, cutoff time.Time) (int64, error)
	List(ctx context.Context, from, to time.Time, opt ...FilterOption) ([]*statsmodel.RequestStat, error)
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

func (r *repository) UpsertBatch(ctx context.Context, rows []*statsmodel.RequestStat) error {
	if len(rows) == 0 {
		return nil
	}
	if err := r.db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{
				{Name: "scope"},
				{Name: "route_path"},
				{Name: "route_id"},
				{Name: "app_id"},
				{Name: "project_id"},
				{Name: "deployment_id"},
				{Name: "bucket_start"},
				{Name: "status_code"},
				{Name: "method"},
			},
			DoUpdates: clause.Assignments(map[string]any{
				"request_count":  gorm.Expr("proxy_request_stats.request_count + excluded.request_count"),
				"latency_sum_ns": gorm.Expr("proxy_request_stats.latency_sum_ns + excluded.latency_sum_ns"),
				"latency_max_ns": gorm.Expr("MAX(proxy_request_stats.latency_max_ns, excluded.latency_max_ns)"),
				"latency_min_ns": gorm.Expr("MIN(proxy_request_stats.latency_min_ns, excluded.latency_min_ns)"),
			}),
		}).
		Create(rows).Error; err != nil {
		return database.MapGormError(err)
	}
	return nil
}

func (r *repository) ListWindow(ctx context.Context, scope statsmodel.Scope, routePath *string, from, to time.Time) ([]*statsmodel.RequestStat, error) {
	db := r.db.WithContext(ctx).
		Where("scope = ?", scope).
		Where("bucket_start >= ?", from.UTC()).
		Where("bucket_start < ?", to.UTC())
	if routePath != nil {
		db = db.Where("route_path = ?", *routePath)
	}

	var rows []*statsmodel.RequestStat
	if err := db.Order("bucket_start ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *repository) List(ctx context.Context, from, to time.Time, opt ...FilterOption) ([]*statsmodel.RequestStat, error) {
	f := newFilter(opt...)
	db := r.db.WithContext(ctx).
		Model(&statsmodel.RequestStat{}).
		Where("scope = ?", f.Scope).
		Where("bucket_start >= ?", from.UTC()).
		Where("bucket_start < ?", to.UTC())

	if f.AppID != nil {
		db = db.Where("app_id = ?", *f.AppID)
	}
	if f.DeploymentID != nil {
		db = db.Where("deployment_id = ?", *f.DeploymentID)
	}
	if f.ProjectID != nil {
		db = db.Where("project_id = ?", *f.ProjectID)
	}
	if f.RoutePath != nil {
		db = db.Where("route_path = ?", *f.RoutePath)
	}
	if f.RouteID != nil {
		db = db.Where("route_id = ?", *f.RouteID)
	}
	if f.Limit != nil {
		db = db.Limit(*f.Limit)
	}

	var rows []*statsmodel.RequestStat
	if err := db.Order("bucket_start ASC").Find(&rows).Error; err != nil {
		return nil, database.MapGormError(err)
	}

	return rows, nil
}

func (r *repository) PruneOlderThan(ctx context.Context, cutoff time.Time) (int64, error) {
	res := r.db.WithContext(ctx).Where("bucket_start < ?", cutoff.UTC()).Delete(&statsmodel.RequestStat{})

	if res.Error != nil {
		return 0, database.MapGormError(res.Error)
	}

	return res.RowsAffected, nil
}
