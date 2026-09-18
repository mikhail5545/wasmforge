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

package auth

import (
	"context"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	routemodel "github.com/mikhail5545/wasmforge/internal/models/route"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Repository interface {
	DB() *gorm.DB
	WithTx(databased database.Databased) Repository
	Transaction(ctx context.Context, fn func(Repository) error) error
	GetRouteAuthConfig(ctx context.Context, routeID uuid.UUID) (*routemodel.AuthConfig, error)
	// GetAuthConfig is the proxy read-model alias. It keeps the request path
	// independent from the route-auth write API while both use the same data.
	GetAuthConfig(ctx context.Context, routeID uuid.UUID) (*routemodel.AuthConfig, error)
	GetRouteAuthValidation(ctx context.Context, routeID uuid.UUID) (*routemodel.AuthValidation, error)
	GetRouteAuthIssuance(ctx context.Context, routeID uuid.UUID) (*routemodel.AuthIssuance, error)
	CreateAuthConfig(ctx context.Context, config *routemodel.AuthConfig) error
	CreateAuthValidation(ctx context.Context, validation *routemodel.AuthValidation) error
	CreateAuthIssuance(ctx context.Context, issuance *routemodel.AuthIssuance) error
	UpdateAuthConfig(ctx context.Context, fields []string, config *routemodel.AuthConfig, routeID uuid.UUID, version int64) error
	UpdateAuthValidation(ctx context.Context, fields []string, validation *routemodel.AuthValidation, routeID uuid.UUID) error
	UpdateAuthIssuance(ctx context.Context, fields []string, issuance *routemodel.AuthIssuance, routeID uuid.UUID) error
	DeleteAuthConfig(ctx context.Context, routeID uuid.UUID, version int64) error
	DeleteAuthValidation(ctx context.Context, routeID uuid.UUID) error
	DeleteAuthIssuance(ctx context.Context, routeID uuid.UUID) error
	ReplaceAuthConfig(ctx context.Context, spec ConfigSpec, routeID uuid.UUID, version int64) error
	SetEnabled(ctx context.Context, routeID uuid.UUID, enabled bool, version int64) error
	AuthIssuanceReferencingCryptoMaterialCount(ctx context.Context, keyID string) (int64, error)
}

type repository struct {
	db *gorm.DB
}

type (
	ConfigSpec struct {
		Enabled        bool
		IssueTokens    bool
		ValidateTokens bool

		Issuance   *IssuanceSpec
		Validation *ValidationSpec
	}

	IssuanceSpec struct {
		Backend        routemodel.AuthIssuanceBackend
		KeyID          string
		ProviderKeyRef *string
		Algorithm      string
		Issuer         string
		Audiences      []string
		ClaimsMapping  map[string]string
		TTL            int
	}

	ValidationSpec struct {
		Backend                          routemodel.AuthValidationBackend
		JWKSUrl                          *string
		ExpectedIssuer                   string
		ExpectedAudiences                []string
		ExpectedAudienceMatchingStrategy routemodel.AudienceMatchingStrategy
		AllowedAlgorithms                []string
		RequiredClaims                   []string
	}
)

func New(db *gorm.DB) Repository {
	return &repository{
		db: db,
	}
}

func (r *repository) DB() *gorm.DB {
	return r.db
}

func (r *repository) WithTx(databased database.Databased) Repository {
	return &repository{
		db: databased.DB(),
	}
}

func (r *repository) Transaction(ctx context.Context, fn func(Repository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(New(tx))
	})
}

func (r *repository) GetRouteAuthConfig(ctx context.Context, routeID uuid.UUID) (*routemodel.AuthConfig, error) {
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

func (r *repository) GetAuthConfig(ctx context.Context, routeID uuid.UUID) (*routemodel.AuthConfig, error) {
	return r.GetRouteAuthConfig(ctx, routeID)
}

func (r *repository) GetRouteAuthValidation(ctx context.Context, routeID uuid.UUID) (*routemodel.AuthValidation, error) {
	var validation *routemodel.AuthValidation
	if err := r.db.WithContext(ctx).
		Model(&routemodel.AuthValidation{}).
		Where("route_id = ?", routeID).
		First(&validation).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return validation, nil
}

func (r *repository) GetRouteAuthIssuance(ctx context.Context, routeID uuid.UUID) (*routemodel.AuthIssuance, error) {
	var issuance *routemodel.AuthIssuance
	if err := r.db.WithContext(ctx).
		Model(&routemodel.AuthIssuance{}).
		Where("route_id = ?", routeID).
		First(&issuance).Error; err != nil {
		return nil, database.MapGormError(err)
	}
	return issuance, nil
}

func (r *repository) CreateAuthConfig(ctx context.Context, config *routemodel.AuthConfig) error {
	if err := r.db.WithContext(ctx).Create(config).Error; err != nil {
		return database.MapGormError(err)
	}
	return nil
}

func (r *repository) CreateAuthValidation(ctx context.Context, validation *routemodel.AuthValidation) error {
	if err := r.db.WithContext(ctx).Create(validation).Error; err != nil {
		return database.MapGormError(err)
	}
	return nil
}

func (r *repository) CreateAuthIssuance(ctx context.Context, issuance *routemodel.AuthIssuance) error {
	if err := r.db.WithContext(ctx).Create(issuance).Error; err != nil {
		return database.MapGormError(err)
	}
	return nil
}

func (r *repository) UpdateAuthConfig(ctx context.Context, fields []string, config *routemodel.AuthConfig, routeID uuid.UUID, version int64) error {
	if len(fields) == 0 {
		return nil
	}

	fields = append(fields, "version")
	config.Version += 1

	res := r.db.WithContext(ctx).
		Model(&routemodel.AuthConfig{}).
		Where("route_id = ? AND version = ?", routeID, version).
		Select(fields).
		Updates(config)

	if res.Error != nil {
		return database.MapGormError(res.Error)
	}

	if res.RowsAffected == 0 {
		var count int64
		if err := r.db.WithContext(ctx).Model(&routemodel.AuthConfig{}).Where("route_id = ?", routeID).Count(&count).Error; err != nil {
			return database.MapGormError(err)
		}
		if count == 0 {
			return database.ErrNotFound
		}
		return database.ErrOptimisticLockConflict
	}

	return nil
}

func (r *repository) UpdateAuthValidation(ctx context.Context, fields []string, validation *routemodel.AuthValidation, routeID uuid.UUID) error {
	if len(fields) == 0 {
		return nil
	}

	res := r.db.WithContext(ctx).
		Model(&routemodel.AuthValidation{}).
		Where("route_id = ?", routeID).
		Select(fields).
		Updates(validation)

	if res.Error != nil {
		return database.MapGormError(res.Error)
	}

	if res.RowsAffected == 0 {
		var count int64
		if err := r.db.WithContext(ctx).Model(&routemodel.AuthValidation{}).Where("route_id = ?", routeID).Count(&count).Error; err != nil {
			return database.MapGormError(err)
		}
		if count == 0 {
			return database.ErrNotFound
		}
		return database.ErrOptimisticLockConflict
	}

	return nil
}

func (r *repository) UpdateAuthIssuance(ctx context.Context, fields []string, issuance *routemodel.AuthIssuance, routeID uuid.UUID) error {
	if len(fields) == 0 {
		return nil
	}

	res := r.db.WithContext(ctx).
		Model(&routemodel.AuthIssuance{}).
		Where("route_id = ?", routeID).
		Select(fields).
		Updates(issuance)

	if res.Error != nil {
		return database.MapGormError(res.Error)
	}

	if res.RowsAffected == 0 {
		var count int64
		if err := r.db.WithContext(ctx).Model(&routemodel.AuthIssuance{}).Where("route_id = ?", routeID).Count(&count).Error; err != nil {
			return database.MapGormError(err)
		}
		if count == 0 {
			return database.ErrNotFound
		}
		return database.ErrOptimisticLockConflict
	}

	return nil
}

func (r *repository) DeleteAuthConfig(ctx context.Context, routeID uuid.UUID, version int64) error {
	res := r.db.WithContext(ctx).
		Where("route_id = ? AND version = ?", routeID, version).
		Delete(&routemodel.AuthConfig{})

	if res.Error != nil {
		return database.MapGormError(res.Error)
	}

	if res.RowsAffected == 0 {
		var count int64
		if err := r.db.WithContext(ctx).Model(&routemodel.AuthConfig{}).Where("route_id = ?", routeID).Count(&count).Error; err != nil {
			return database.MapGormError(err)
		}
		if count == 0 {
			return database.ErrNotFound
		}
		return database.ErrOptimisticLockConflict
	}

	return nil
}

func (r *repository) DeleteAuthValidation(ctx context.Context, routeID uuid.UUID) error {
	res := r.db.WithContext(ctx).
		Where("route_id = ?", routeID).
		Delete(&routemodel.AuthValidation{})

	if res.Error != nil {
		return database.MapGormError(res.Error)
	}

	if res.RowsAffected == 0 {
		var count int64
		if err := r.db.WithContext(ctx).Model(&routemodel.AuthValidation{}).Where("route_id = ?", routeID).Count(&count).Error; err != nil {
			return database.MapGormError(err)
		}
		if count == 0 {
			return database.ErrNotFound
		}
		return database.ErrOptimisticLockConflict
	}

	return nil
}

func (r *repository) DeleteAuthIssuance(ctx context.Context, routeID uuid.UUID) error {
	res := r.db.WithContext(ctx).
		Where("route_id = ?", routeID).
		Delete(&routemodel.AuthIssuance{})

	if res.Error != nil {
		return database.MapGormError(res.Error)
	}

	if res.RowsAffected == 0 {
		var count int64
		if err := r.db.WithContext(ctx).Model(&routemodel.AuthIssuance{}).Where("route_id = ?", routeID).Count(&count).Error; err != nil {
			return database.MapGormError(err)
		}
		if count == 0 {
			return database.ErrNotFound
		}
		return database.ErrOptimisticLockConflict
	}
	return nil
}

func (r *repository) ReplaceAuthConfig(ctx context.Context, spec ConfigSpec, routeID uuid.UUID, version int64) error {
	tx := r.db.WithContext(ctx)

	res := tx.Model(&routemodel.AuthConfig{}).
		Where("route_id = ? AND version = ?", routeID, version).
		Updates(map[string]any{
			"enabled":         spec.Enabled,
			"issue_tokens":    spec.IssueTokens,
			"validate_tokens": spec.ValidateTokens,
			"version":         version + 1,
		})
	if res.Error != nil {
		return database.MapGormError(res.Error)
	}

	if res.RowsAffected == 0 {
		var count int64
		if err := tx.Model(&routemodel.AuthConfig{}).Where("route_id = ?", routeID).Count(&count).Error; err != nil {
			return database.MapGormError(err)
		}
		if count == 0 {
			return database.ErrNotFound
		}
		return database.ErrOptimisticLockConflict
	}

	if spec.Issuance == nil {
		if err := tx.Where("route_id = ?").Delete(&routemodel.AuthIssuance{}).Error; err != nil {
			return database.MapGormError(err)
		}
	}

	err := tx.Model(&routemodel.AuthIssuance{}).
		Where("route_id = ?", routeID).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{
				{Name: "route_id"},
			},
			DoUpdates: clause.AssignmentColumns([]string{
				"backend",
				"key_id",
				"provider_key_ref",
				"algorithm",
				"issuer",
				"audiences",
				"claims_mapping",
				"ttl",
			}),
		}).Create(spec.Issuance).Error
	if err != nil {
		return database.MapGormError(err)
	}

	if spec.Validation == nil {
		if err := tx.Where("route_id = ?").Delete(&routemodel.AuthValidation{}).Error; err != nil {
			return database.MapGormError(err)
		}
	}

	err = tx.Model(&routemodel.AuthValidation{}).
		Where("route_id = ?", routeID).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{
				{Name: "route_id"},
			},
			DoUpdates: clause.AssignmentColumns([]string{
				"backend",
				"jwks_url",
				"expected_issuer",
				"expected_audiences",
				"expected_audience_matching_strategy",
				"allowed_algorithms",
				"required_claims",
			}),
		}).Create(spec.Validation).Error
	if err != nil {
		return database.MapGormError(err)
	}

	return nil
}

func (r *repository) SetEnabled(ctx context.Context, routeID uuid.UUID, enabled bool, version int64) error {
	res := r.db.WithContext(ctx).Model(&routemodel.AuthConfig{}).
		Where("route_id = ? AND version = ?", routeID, version).
		Updates(map[string]any{
			"enabled": enabled,
			"version": version + 1,
		})
	if res.Error != nil {
		return database.MapGormError(res.Error)
	}

	if res.RowsAffected == 0 {
		var count int64
		if err := r.db.WithContext(ctx).Model(&routemodel.AuthConfig{}).Where("route_id = ?", routeID).Count(&count).Error; err != nil {
			return database.MapGormError(err)
		}
		if count == 0 {
			return database.ErrNotFound
		}
		return database.ErrOptimisticLockConflict
	}

	return nil
}

func (r *repository) AuthIssuanceReferencingCryptoMaterialCount(ctx context.Context, keyID string) (int64, error) {
	var count int64

	if err := r.db.WithContext(ctx).
		Model(&routemodel.AuthIssuance{}).
		Where("key_id = ?", keyID).
		Count(&count).Error; err != nil {
		return 0, database.MapGormError(err)
	}
	return count, nil
}
