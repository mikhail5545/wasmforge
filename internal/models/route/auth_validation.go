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

package route

import (
	"errors"
	"net/url"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database/sqltypes"
	validationutil "github.com/mikhail5545/wasmforge/internal/util/validation"
)

type AuthValidationBackend string
type AudienceMatchingStrategy string

const (
	AuthValidationBackendJWKS     AuthValidationBackend = "jwks"
	AuthValidationBackendDatabase AuthValidationBackend = "database"

	// AudienceMatchingStrategyExact requires that the token audiences match exactly the expected audiences (order does not matter).
	// The order of audiences does not matter, but the sets must be equal.
	AudienceMatchingStrategyExact AudienceMatchingStrategy = "exact"
	// AudienceMatchingStrategySubset requires that the token audiences are a subset of the expected audiences.
	// The token can have fewer audiences than expected, but all of them must be present in the expected audiences.
	AudienceMatchingStrategySubset AudienceMatchingStrategy = "subset"
	// AudienceMatchingStrategySuperset requires that the token audiences are a superset of the expected audiences.
	// The token can have more audiences than expected, but all the expected audiences must be present in the token.
	AudienceMatchingStrategySuperset AudienceMatchingStrategy = "superset"
	// AudienceMatchingStrategyAny requires that the token audiences contain at least one of the expected audiences.
	AudienceMatchingStrategyAny AudienceMatchingStrategy = "any"
)

type AuthValidation struct {
	RouteID uuid.UUID `gorm:"type:uuid;primaryKey" json:"routeId"`

	Backend                          AuthValidationBackend    `gorm:"type:varchar(32);not null" json:"backend"`
	JWKSUrl                          *string                  `gorm:"type:varchar(300)" json:"jwksUrl,omitempty"`
	JWKSCacheTTL                     *int                     `json:"jwksCacheTtl,omitempty"`
	ExpectedIssuer                   string                   `gorm:"type:varchar(300);not null" json:"expectedIssuer"`
	ExpectedAudiences                sqltypes.StringSlice     `gorm:"type:jsonb;not null" json:"expectedAudiences"`
	ExpectedAudienceMatchingStrategy AudienceMatchingStrategy `gorm:"type:varchar(32);not null;default:'any'" json:"expectedAudienceMatchingStrategy"`
	AllowedAlgorithms                sqltypes.StringSlice     `gorm:"type:jsonb;not null" json:"allowedAlgorithms"`
	RequiredClaims                   sqltypes.StringSlice     `gorm:"type:jsonb" json:"requiredClaims,omitempty"`
}

func (a *AuthValidation) Validate() error {
	if a == nil {
		return nil
	}

	return validation.ValidateStruct(a,
		validation.Field(&a.Backend, validation.Required, validation.In(
			AuthValidationBackendJWKS,
			AuthValidationBackendDatabase,
		)),
		validation.Field(&a.JWKSUrl, validation.When(
			a.Backend == AuthValidationBackendJWKS,
			validation.Required, validation.Length(1, 300), validation.By(validateJWKSUrl),
		).Else(validation.Nil)),
		validation.Field(&a.JWKSCacheTTL, validation.When(
			a.Backend == AuthValidationBackendJWKS,
			validation.Required, validation.Min(1), validation.Max(86400),
		).Else(validation.Nil)),
		validation.Field(&a.ExpectedIssuer, validation.Required, validation.Length(1, 300)),
		validation.Field(&a.ExpectedAudiences, validation.Required, validation.Each(validation.Length(1, 300))),
		validation.Field(&a.ExpectedAudienceMatchingStrategy, validation.Required, validation.In(
			AudienceMatchingStrategyExact,
			AudienceMatchingStrategySubset,
			AudienceMatchingStrategySuperset,
			AudienceMatchingStrategyAny,
		)),
		validation.Field(&a.AllowedAlgorithms, validation.Required, validation.Each(validation.Length(1, 16), validation.In(SupportedAlgorithms...))),
		validation.Field(&a.RequiredClaims, validation.Each(validation.Length(1, 300))),
	)
}

func (*AuthValidation) TableName() string {
	return "route_auth_validations"
}

func validateJWKSUrl(value any) error {
	var strUrl string
	if err := validationutil.ExtractValue(&strUrl, value); err != nil {
		return err
	}
	if strUrl == "" {
		return nil
	}

	jwksUrl, err := url.Parse(strUrl)
	if err != nil {
		return errors.New("JWKS URL is invalid")
	}

	if jwksUrl.Scheme != "https" {
		return errors.New("JWKS URL must use https:// scheme")
	}
	if jwksUrl.Host == "" {
		return errors.New("JWKS URL must have a valid host")
	}

	return nil
}
