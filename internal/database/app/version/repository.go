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

package version

import (
	"context"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	versionmodel "github.com/mikhail5545/wasmforge/internal/models/app/version"
	"gorm.io/gorm"
)

type Repository interface {
	DB() *gorm.DB
	WithTx(databased database.Databased) Repository
	Transaction(ctx context.Context, fn func(Repository) error) error
	Get(ctx context.Context, opt ...FilterOption) (*versionmodel.AppVersion, error)
	List(ctx context.Context, opt ...FilterOption) ([]*versionmodel.AppVersion, string, error)
	Count(ctx context.Context, opt ...FilterOption) (int64, error)
	UnpaginatedList(ctx context.Context, opt ...FilterOption) ([]*versionmodel.AppVersion, error)
	CreateArtifact(ctx context.Context, artifact *versionmodel.AppVersionArtifact) error
	GetArtifact(ctx context.Context, versionID uuid.UUID) (*versionmodel.AppVersionArtifact, error)
	ListArtifacts(ctx context.Context, versionIDs ...uuid.UUID) ([]*versionmodel.AppVersionArtifact, error)
	Delete(ctx context.Context, opt ...FilterOption) error
	Create(ctx context.Context, version *versionmodel.AppVersion) error
}

type Preload string

const (
	PreloadArtifact Preload = "Artifact"
)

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

func (r *repository) Get(ctx context.Context, opt ...FilterOption) (*versionmodel.AppVersion, error) {
	return r.get(ctx, newFilter(opt...))
}

func (r *repository) List(ctx context.Context, opt ...FilterOption) ([]*versionmodel.AppVersion, string, error) {
	return r.list(ctx, newFilter(opt...))
}

func (r *repository) UnpaginatedList(ctx context.Context, opt ...FilterOption) ([]*versionmodel.AppVersion, error) {
	return r.unpaginatedList(ctx, newFilter(opt...))
}

func (r *repository) Count(ctx context.Context, opt ...FilterOption) (int64, error) {
	return r.count(ctx, newFilter(opt...))
}

func (r *repository) Delete(ctx context.Context, opt ...FilterOption) error {
	return r.delete(ctx, newFilter(opt...))
}

func (r *repository) Create(ctx context.Context, version *versionmodel.AppVersion) error {
	if err := r.db.WithContext(ctx).Create(version).Error; err != nil {
		return database.MapGormError(err)
	}
	return nil
}

func (r *repository) CreateArtifact(ctx context.Context, artifact *versionmodel.AppVersionArtifact) error {
	if err := r.db.WithContext(ctx).Create(artifact).Error; err != nil {
		return database.MapGormError(err)
	}
	return nil
}

func (r *repository) GetArtifact(ctx context.Context, versionID uuid.UUID) (*versionmodel.AppVersionArtifact, error) {
	db := r.db.WithContext(ctx).
		Model(&versionmodel.AppVersionArtifact{}).
		Where("app_version_id = ?", versionID)

	var artifact versionmodel.AppVersionArtifact
	if err := db.First(&artifact).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return &artifact, nil
}

func (r *repository) ListArtifacts(ctx context.Context, versionIDs ...uuid.UUID) ([]*versionmodel.AppVersionArtifact, error) {
	if len(versionIDs) == 0 {
		return []*versionmodel.AppVersionArtifact{}, nil
	}
	var artifacts []*versionmodel.AppVersionArtifact
	if err := r.db.WithContext(ctx).
		Model(&versionmodel.AppVersionArtifact{}).
		Where("app_version_id IN ?", versionIDs).
		Find(&artifacts).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return artifacts, nil
}
