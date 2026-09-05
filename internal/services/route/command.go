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
	"encoding/json"
	"net/http"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/go-ozzo/ozzo-validation/v4/is"
	"github.com/google/uuid"
	routemodel "github.com/mikhail5545/wasmforge/internal/models/route"
	"github.com/mikhail5545/wasmforge/internal/util/patch"
	validationutil "github.com/mikhail5545/wasmforge/internal/util/validation"
)

type (
	GetCommand struct {
		ID   *uuid.UUID
		Path *string
	}

	ListCommand struct {
		IDs            uuid.UUIDs
		Paths          []string
		TargetURLs     []string
		Enabled        *bool
		OrderField     routemodel.OrderField
		OrderDirection string
		PageSize       int
		PageToken      string
	}

	CreateCommand struct {
		Path                  string
		TargetURL             string
		IdleConnTimeout       int
		ExpectContinueTimeout int
		TLSHandshakeTimeout   int
		MaxIdleCons           *int
		MaxIdleConsPerHost    *int
		MaxConsPerHost        *int
		ResponseHeaderTimeout *int

		Methods []MethodSpec
	}

	MethodSpec struct {
		Method                 string
		MaxRequestPayloadBytes *int64
		RequestTimeoutMs       *int
		ResponseTimeoutMs      *int
		RateLimitPerMinute     *int
		RequireAuthentication  bool
		AllowedAuthSchemes     json.RawMessage
		Metadata               json.RawMessage
	}

	UpdateCommand struct {
		ID uuid.UUID

		Path                  patch.Optional[string]
		TargetURL             patch.Optional[string]
		IdleConnTimeout       patch.Optional[int]
		ExpectContinueTimeout patch.Optional[int]
		TLSHandshakeTimeout   patch.Optional[int]
		MaxIdleCons           patch.Optional[int]
		MaxIdleConsPerHost    patch.Optional[int]
		MaxConsPerHost        patch.Optional[int]
		ResponseHeaderTimeout patch.Optional[int]
	}

	EnableCommand struct {
		ID uuid.UUID
	}

	DisableCommand struct {
		ID uuid.UUID
	}

	DeleteCommand struct {
		ID uuid.UUID
	}

	CreateOrUpdateAuthConfigCommand struct {
		RouteID             uuid.UUID
		ValidateTokens      bool
		IssueTokens         bool
		KeyBackendType      routemodel.KeyBackendType
		JWKSUrl             string
		JWKSCacheTTLSeconds *int
		ClaimsMapping       json.RawMessage
		AllowedAlgorithms   json.RawMessage
		Metadata            routemodel.AuthConfigMetadata
	}
)

func (c GetCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.By(validationutil.ValidateUUIDv7), validation.When(c.Path == nil, validation.Required)),
		validation.Field(&c.Path, validation.By(validationutil.ValidatePath), validation.When(c.ID == nil, validation.Required)),
	)
}

func (c ListCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.IDs, validation.Each(validation.By(validationutil.ValidateUUIDv7))),
		validation.Field(&c.Paths, validation.Each(validation.By(validationutil.ValidatePath))),
		validation.Field(&c.TargetURLs, validation.Each(is.URL)),
		validation.Field(&c.OrderField, validation.In(
			routemodel.OrderFieldPath,
			routemodel.OrderFieldTargetURL,
			routemodel.OrderFieldEnabled,
			routemodel.OrderFieldCreatedAt,
			routemodel.OrderFieldUpdatedAt,
		)),
		validation.Field(&c.OrderDirection, validation.Required, validation.In("asc", "desc", "ASC", "DESC")),
		validation.Field(&c.PageSize, validation.Required, validation.Min(1), validation.Max(100)),
	)
}

func (c CreateCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.Path, validationutil.PathRule(true)...),
		validation.Field(&c.TargetURL, validation.Required, is.URL),
		validation.Field(&c.IdleConnTimeout, validation.Min(0)),
		validation.Field(&c.ExpectContinueTimeout, validation.Min(0)),
		validation.Field(&c.TLSHandshakeTimeout, validation.Min(0)),
		validation.Field(&c.MaxIdleCons, validation.NilOrNotEmpty, validation.Min(1)),
		validation.Field(&c.MaxIdleConsPerHost, validation.NilOrNotEmpty, validation.Min(1)),
		validation.Field(&c.MaxConsPerHost, validation.NilOrNotEmpty, validation.Min(1)),
		validation.Field(&c.ResponseHeaderTimeout, validation.NilOrNotEmpty, validation.Min(0)),
		validation.Field(&c.Methods, validation.Length(0, 9), validation.Each(validation.By(validateMethodSpec))),
	)
}

func (c UpdateCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&c.Path, validation.By(validationutil.ValidateOptional[string](validationutil.PathRule(false)...))),
		validation.Field(&c.TargetURL, validation.By(validationutil.ValidateOptional[string](is.URL))),
		validation.Field(&c.IdleConnTimeout, validation.By(validationutil.ValidateOptional[int](validation.Min(0)))),
		validation.Field(&c.ExpectContinueTimeout, validation.By(validationutil.ValidateOptional[int](validation.Min(0)))),
		validation.Field(&c.TLSHandshakeTimeout, validation.By(validationutil.ValidateOptional[int](validation.Min(0)))),
		validation.Field(&c.MaxIdleCons, validation.By(validationutil.ValidateOptional[int](validation.Min(1)))),
		validation.Field(&c.MaxIdleConsPerHost, validation.By(validationutil.ValidateOptional[int](validation.Min(1)))),
		validation.Field(&c.MaxConsPerHost, validation.By(validationutil.ValidateOptional[int](validation.Min(1)))),
		validation.Field(&c.ResponseHeaderTimeout, validation.By(validationutil.ValidateOptional[int](validation.Min(0)))),
	)
}

func (c EnableCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
	)
}

func (c DisableCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
	)
}

func (c DeleteCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
	)
}

func (c CreateOrUpdateAuthConfigCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.RouteID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&c.KeyBackendType, validation.Required, validation.In(
			routemodel.KeyBackendTypeDatabase,
			routemodel.KeyBackendTypeEnv,
			routemodel.KeyBackendTypeJWKS,
		)),
		validation.Field(&c.JWKSCacheTTLSeconds, validation.Min(1), validation.Max(2*60*60)),
	)
}

func validateMethodSpec(value any) error {
	var spec MethodSpec
	if err := validationutil.ExtractValue(&spec, value); err != nil {
		return err
	}
	return validation.ValidateStruct(&spec,
		validation.Field(&spec.Method, validation.Required, validation.In(
			http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch,
			http.MethodHead, http.MethodOptions, http.MethodConnect, http.MethodTrace,
		)),
		validation.Field(&spec.MaxRequestPayloadBytes, validation.NilOrNotEmpty, validation.Min(int64(1))),
		validation.Field(&spec.RequestTimeoutMs, validation.NilOrNotEmpty, validation.Min(1)),
		validation.Field(&spec.ResponseTimeoutMs, validation.NilOrNotEmpty, validation.Min(1)),
		validation.Field(&spec.RateLimitPerMinute, validation.NilOrNotEmpty, validation.Min(1)),
	)
}
