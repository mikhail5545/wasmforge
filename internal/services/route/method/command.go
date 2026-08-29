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

package method

import (
	"encoding/json"
	"net/http"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/google/uuid"
	validationutil "github.com/mikhail5545/wasmforge/internal/util/validation"
)

type (
	GetCommand struct {
		ID      *uuid.UUID
		RouteID *uuid.UUID
		Method  *string
	}

	ListCommand struct {
		RouteID uuid.UUID
	}

	SetCommand struct {
		RouteID uuid.UUID
		Methods []Spec
	}

	Spec struct {
		Method                 string
		MaxRequestPayloadBytes *int64
		RequestTimeoutMs       *int
		ResponseTimeoutMs      *int
		RateLimitPerMinute     *int
		RequireAuthentication  bool
		AllowedAuthSchemes     json.RawMessage
		Metadata               json.RawMessage
	}

	DeleteCommand struct {
		ID uuid.UUID
	}

	DeleteAllCommand struct {
		RouteID uuid.UUID
	}
)

func (c GetCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.By(validationutil.ValidateUUIDv7), validation.When(
			c.RouteID == nil || c.Method == nil, validation.Required,
		)),
		validation.Field(&c.RouteID, validation.By(validationutil.ValidateUUIDv7), validation.When(
			c.ID == nil, validation.Required,
		)),
		validation.Field(&c.Method, validation.In(
			http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch,
			http.MethodHead, http.MethodOptions, http.MethodConnect, http.MethodTrace,
		), validation.When(
			c.ID == nil, validation.Required,
		)),
	)
}

func (c ListCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.RouteID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
	)
}

func (c SetCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.RouteID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&c.Methods, validation.Length(0, 9), validation.Required, validation.Each(validation.By(validateSpec))),
	)
}

func (c DeleteCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
	)
}

func (c DeleteAllCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.RouteID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
	)
}

func validateSpec(value any) error {
	var spec Spec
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
