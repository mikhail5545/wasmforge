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
	"net/http"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	routemodel "github.com/mikhail5545/wasmforge/internal/models/route"
	authservice "github.com/mikhail5545/wasmforge/internal/services/route/auth"
)

type (
	GetRequest struct {
		RouteID string `param:"routeId" json:"-"`
	}

	CreateRequest struct {
		RouteID string `param:"routeId" json:"-"`

		IssueTokens    bool `json:"issueTokens"`
		ValidateTokens bool `json:"validateTokens"`

		Validation *ValidationSpec `json:"validation,omitempty"`
		Issuance   *IssuanceSpec   `json:"issuance,omitempty"`
	}

	IssuanceSpec struct {
		Backend        routemodel.AuthIssuanceBackend `json:"backend"`
		KeyID          string                         `json:"keyId"`
		ProviderKeyRef *string                        `json:"providerKeyRef,omitempty"`
		Algorithm      string                         `json:"algorithm"`
		Issuer         string                         `json:"issuer"`
		Audiences      []string                       `json:"audiences,omitempty"`
		ClaimsMapping  map[string]string              `json:"claimsMapping,omitempty"`
		TTL            int                            `json:"ttl"`
	}

	ValidationSpec struct {
		Backend                          routemodel.AuthValidationBackend    `json:"backend"`
		JWKSUrl                          *string                             `json:"jwksUrl,omitempty"`
		ExpectedIssuer                   string                              `json:"expectedIssuer"`
		ExpectedAudiences                []string                            `json:"expectedAudiences,omitempty"`
		ExpectedAudienceMatchingStrategy routemodel.AudienceMatchingStrategy `json:"expectedAudienceMatchingStrategy"`
		AllowedAlgorithms                []string                            `json:"allowedAlgorithms,omitempty"`
		RequiredClaims                   []string                            `json:"requiredClaims,omitempty"`
	}

	UpdateRequest struct {
		RouteID string `param:"routeId" json:"-"`

		IssueTokens    bool `json:"issueTokens"`
		ValidateTokens bool `json:"validateTokens"`

		Validation *ValidationSpec `json:"validation,omitempty"`
		Issuance   *IssuanceSpec   `json:"issuance,omitempty"`
	}

	EnableRequest struct {
		RouteID string `param:"routeId" json:"-"`
	}

	DisableRequest struct {
		RouteID string `param:"routeId" json:"-"`
	}

	DeleteRequest struct {
		RouteID string `param:"routeId" json:"-"`
	}
)

func (r GetRequest) ToCommand() (authservice.GetCommand, error) {
	routeID, err := uuid.Parse(r.RouteID)
	if err != nil {
		return authservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "Invalid routeId format")
	}
	return authservice.GetCommand{RouteID: routeID}, nil
}

func (r CreateRequest) ToCommand() (authservice.CreateCommand, error) {
	routeID, err := uuid.Parse(r.RouteID)
	if err != nil {
		return authservice.CreateCommand{}, echo.NewHTTPError(http.StatusBadRequest, "Invalid routeId format")
	}

	return authservice.CreateCommand{
		RouteID:        routeID,
		IssueTokens:    r.IssueTokens,
		ValidateTokens: r.ValidateTokens,
		Issuance:       r.Issuance.ToServiceSpec(),
		Validation:     r.Validation.ToServiceSpec(),
	}, nil
}

func (r UpdateRequest) ToCommand() (authservice.UpdateCommand, error) {
	routeID, err := uuid.Parse(r.RouteID)
	if err != nil {
		return authservice.UpdateCommand{}, echo.NewHTTPError(http.StatusBadRequest, "Invalid routeId format")
	}
	return authservice.UpdateCommand{
		RouteID:        routeID,
		IssueTokens:    r.IssueTokens,
		ValidateTokens: r.ValidateTokens,
		Issuance:       r.Issuance.ToServiceSpec(),
		Validation:     r.Validation.ToServiceSpec(),
	}, nil
}

func (r EnableRequest) ToCommand() (authservice.EnableCommand, error) {
	routeID, err := uuid.Parse(r.RouteID)
	if err != nil {
		return authservice.EnableCommand{}, echo.NewHTTPError(http.StatusBadRequest, "Invalid routeId format")
	}
	return authservice.EnableCommand{RouteID: routeID}, nil
}

func (r DisableRequest) ToCommand() (authservice.DisableCommand, error) {
	routeID, err := uuid.Parse(r.RouteID)
	if err != nil {
		return authservice.DisableCommand{}, echo.NewHTTPError(http.StatusBadRequest, "Invalid routeId format")
	}
	return authservice.DisableCommand{RouteID: routeID}, nil
}

func (r DeleteRequest) ToCommand() (authservice.DeleteCommand, error) {
	routeID, err := uuid.Parse(r.RouteID)
	if err != nil {
		return authservice.DeleteCommand{}, echo.NewHTTPError(http.StatusBadRequest, "Invalid routeId format")
	}
	return authservice.DeleteCommand{RouteID: routeID}, nil
}

func (s *IssuanceSpec) ToServiceSpec() *authservice.IssuanceSpec {
	if s == nil {
		return nil
	}

	return &authservice.IssuanceSpec{
		Backend:        s.Backend,
		KeyID:          s.KeyID,
		ProviderKeyRef: s.ProviderKeyRef,
		Algorithm:      s.Algorithm,
		Issuer:         s.Issuer,
		Audiences:      s.Audiences,
		ClaimsMapping:  s.ClaimsMapping,
		TTL:            s.TTL,
	}
}

func (s *ValidationSpec) ToServiceSpec() *authservice.ValidationSpec {
	if s == nil {
		return nil
	}

	return &authservice.ValidationSpec{
		Backend:                          s.Backend,
		JWKSUrl:                          s.JWKSUrl,
		ExpectedIssuer:                   s.ExpectedIssuer,
		ExpectedAudiences:                s.ExpectedAudiences,
		ExpectedAudienceMatchingStrategy: s.ExpectedAudienceMatchingStrategy,
		AllowedAlgorithms:                s.AllowedAlgorithms,
		RequiredClaims:                   s.RequiredClaims,
	}
}
