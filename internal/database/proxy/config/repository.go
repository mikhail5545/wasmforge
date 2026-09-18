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

package config

import (
	"context"

	"github.com/mikhail5545/wasmforge/internal/database"
	proxymodel "github.com/mikhail5545/wasmforge/internal/models/proxy/config"
	"gorm.io/gorm"
)

//go:generate mockgen -destination=../../../mocks/database/proxy/config/repository.go -package=config . Repository

type Repository interface {
	Get(ctx context.Context) (*proxymodel.Config, error)
	Create(ctx context.Context, cfg *proxymodel.Config) error
	Update(ctx context.Context, fields []string, cfg *proxymodel.Config) error
}

type repository struct {
	db *gorm.DB
}

func New(db *gorm.DB) Repository {
	return &repository{db: db}
}

func (r *repository) Get(ctx context.Context) (*proxymodel.Config, error) {
	var cfg proxymodel.Config
	err := r.db.WithContext(ctx).Preload("TLSMaterial").First(&cfg).Error
	if err != nil {
		return nil, database.MapGormError(err)
	}
	return &cfg, nil
}

func (r *repository) Create(ctx context.Context, cfg *proxymodel.Config) error {
	if err := r.db.WithContext(ctx).Create(cfg).Error; err != nil {
		return database.MapGormError(err)
	}
	return nil
}

func (r *repository) Update(ctx context.Context, fields []string, cfg *proxymodel.Config) error {
	if len(fields) == 0 {
		return nil
	}

	err := r.db.WithContext(ctx).
		Model(&proxymodel.Config{}).
		Where("id = 1").
		Select(fields).
		Updates(cfg).Error

	if err != nil {
		return database.MapGormError(err)
	}
	return nil
}
