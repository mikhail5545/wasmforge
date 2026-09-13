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
	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/go-ozzo/ozzo-validation/v4/is"
	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database/route/auth"
	routemodel "github.com/mikhail5545/wasmforge/internal/models/route"
	validationutil "github.com/mikhail5545/wasmforge/internal/util/validation"
)

type (
	GetCommand struct {
		RouteID uuid.UUID
	}

	CreateCommand struct {
		RouteID uuid.UUID

		IssueTokens    bool
		ValidateTokens bool

		Issuance   *IssuanceSpec
		Validation *ValidationSpec
	}

	UpdateCommand struct {
		RouteID uuid.UUID

		IssueTokens    bool
		ValidateTokens bool

		Issuance   *IssuanceSpec
		Validation *ValidationSpec
	}

	EnableCommand struct {
		RouteID uuid.UUID
	}

	DisableCommand struct {
		RouteID uuid.UUID
	}

	DeleteCommand struct {
		RouteID uuid.UUID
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

func (c GetCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.RouteID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
	)
}

func (c CreateCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.RouteID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&c.Issuance, validation.When(c.IssueTokens, validation.Required, validation.By(validateIssuance))),
		validation.Field(&c.Validation, validation.When(c.ValidateTokens, validation.Required, validation.By(validateValidation))),
	)
}

func (c UpdateCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.RouteID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&c.Issuance, validation.When(c.IssueTokens, validation.Required, validation.By(validateIssuance))),
		validation.Field(&c.Validation, validation.When(c.ValidateTokens, validation.Required, validation.By(validateValidation))),
	)
}

func (c EnableCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.RouteID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
	)
}

func (c DisableCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.RouteID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
	)
}

func (c DeleteCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.RouteID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
	)
}

func validateIssuance(value any) error {
	var spec IssuanceSpec
	if err := validationutil.ExtractValue(&spec, value); err != nil {
		return err
	}

	return validation.ValidateStruct(&spec,
		validation.Field(&spec.Backend, validation.Required, validation.In(
			routemodel.AuthIssuanceBackendDatabase,
			routemodel.AuthIssuanceBackendAWSKMS,
			routemodel.AuthIssuanceBackendGCPKMS,
		)),
		validation.Field(&spec.KeyID, validation.Required, validation.Length(1, 300)),
		validation.Field(&spec.Algorithm, validation.Required, validation.In(routemodel.SupportedAlgorithmsByBackend[spec.Backend]...)),
		validation.Field(&spec.Issuer, validation.Required, validation.Length(1, 300)),
		validation.Field(&spec.TTL, validation.Required, validation.Min(1)),
		validation.Field(&spec.ProviderKeyRef, validation.Length(1, 300), validation.When(
			spec.Backend == routemodel.AuthIssuanceBackendAWSKMS || spec.Backend == routemodel.AuthIssuanceBackendGCPKMS,
			validation.Required,
		)),
	)
}

func validateValidation(value any) error {
	var spec ValidationSpec
	if err := validationutil.ExtractValue(&spec, value); err != nil {
		return err
	}

	return validation.ValidateStruct(&spec,
		validation.Field(&spec.Backend, validation.Required, validation.In(
			routemodel.AuthValidationBackendDatabase,
			routemodel.AuthValidationBackendJWKS,
		)),
		validation.Field(&spec.JWKSUrl, validation.Length(1, 300), validation.When(
			spec.Backend == routemodel.AuthValidationBackendJWKS,
			validation.Required, is.URL,
		)),
		validation.Field(&spec.ExpectedAudienceMatchingStrategy, validation.Required, validation.In(
			routemodel.AudienceMatchingStrategyExact,
			routemodel.AudienceMatchingStrategySubset,
			routemodel.AudienceMatchingStrategySuperset,
			routemodel.AudienceMatchingStrategyAny,
		)),
		validation.Field(&spec.ExpectedIssuer, validation.Required, validation.Length(1, 300)),
		validation.Field(&spec.ExpectedAudiences, validation.Required, validation.Each(validation.Length(1, 300))),
		validation.Field(&spec.AllowedAlgorithms, validation.Required, validation.Each(validation.In(routemodel.SupportedAlgorithms...))),
		validation.Field(&spec.RequiredClaims, validation.Each(validation.Length(1, 300))),
	)
}

func (c UpdateCommand) toRepoSpec(enabled bool) auth.ConfigSpec {
	spec := auth.ConfigSpec{
		Enabled:        enabled,
		IssueTokens:    c.IssueTokens,
		ValidateTokens: c.ValidateTokens,
	}
	if c.Issuance != nil {
		spec.Issuance = &auth.IssuanceSpec{
			Backend:        c.Issuance.Backend,
			KeyID:          c.Issuance.KeyID,
			ProviderKeyRef: c.Issuance.ProviderKeyRef,
			Algorithm:      c.Issuance.Algorithm,
			Issuer:         c.Issuance.Issuer,
			Audiences:      c.Issuance.Audiences,
			ClaimsMapping:  c.Issuance.ClaimsMapping,
			TTL:            c.Issuance.TTL,
		}
	}
	if c.Validation != nil {
		spec.Validation = &auth.ValidationSpec{
			Backend:                          c.Validation.Backend,
			JWKSUrl:                          c.Validation.JWKSUrl,
			ExpectedIssuer:                   c.Validation.ExpectedIssuer,
			ExpectedAudiences:                c.Validation.ExpectedAudiences,
			ExpectedAudienceMatchingStrategy: c.Validation.ExpectedAudienceMatchingStrategy,
			AllowedAlgorithms:                c.Validation.AllowedAlgorithms,
			RequiredClaims:                   c.Validation.RequiredClaims,
		}
	}
	return spec
}
