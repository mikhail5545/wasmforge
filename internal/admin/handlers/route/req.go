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
	"net/url"
	"strings"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	routemodel "github.com/mikhail5545/wasmforge/internal/models/route"
	routeservice "github.com/mikhail5545/wasmforge/internal/services/route"
	"github.com/mikhail5545/wasmforge/internal/util/patch"
	uuidutil "github.com/mikhail5545/wasmforge/internal/util/uuid"
	validationutil "github.com/mikhail5545/wasmforge/internal/util/validation"
)

type (
	GetRequest struct {
		RouteRef string `param:"routeRef" json:"-"`
	}

	ListRequest struct {
		IDs            []string              `query:"ids"`
		Paths          []string              `query:"paths"`
		TargetURLs     []string              `query:"targetUrls"`
		Enabled        *bool                 `query:"enabled"`
		Search         *string               `query:"search"`
		OrderField     routemodel.OrderField `query:"orderField"`
		OrderDirection string                `query:"orderDirection"`
		PageSize       int                   `query:"pageSize"`
		PageToken      string                `query:"pageToken"`
	}

	CreateRequest struct {
		Path                  string `json:"path"`
		TargetURL             string `json:"targetUrl"`
		IdleConnTimeout       int    `json:"idleConnTimeout"`
		ExpectContinueTimeout int    `json:"expectContinueTimeout"`
		TLSHandshakeTimeout   int    `json:"tlsHandshakeTimeout"`
		MaxIdleCons           *int   `json:"maxIdleCons,omitempty"`
		MaxIdleConsPerHost    *int   `json:"maxIdleConsPerHost,omitempty"`
		MaxConsPerHost        *int   `json:"maxConsPerHost,omitempty"`
		ResponseHeaderTimeout *int   `json:"responseHeaderTimeout,omitempty"`

		Methods []MethodSpec `json:"methods,omitempty"`
	}

	MethodSpec struct {
		Method                 string          `json:"method"`
		MaxRequestPayloadBytes *int64          `json:"maxRequestPayloadBytes,omitempty"`
		RequestTimeoutMs       *int            `json:"requestTimeoutMs,omitempty"`
		ResponseTimeoutMs      *int            `json:"responseTimeoutMs,omitempty"`
		RateLimitPerMinute     *int            `json:"rateLimitPerMinute,omitempty"`
		RequireAuthentication  bool            `json:"requireAuthentication"`
		AllowedAuthSchemas     json.RawMessage `json:"allowedAuthSchemas,omitempty"`
		Metadata               json.RawMessage `json:"metadata,omitempty"`
	}

	UpdateRequest struct {
		ID                    string                 `param:"routeId" json:"-"`
		Path                  patch.Optional[string] `json:"path"`
		TargetURL             patch.Optional[string] `json:"targetUrl"`
		IdleConnTimeout       patch.Optional[int]    `json:"idleConnTimeout"`
		ExpectContinueTimeout patch.Optional[int]    `json:"expectContinueTimeout"`
		TLSHandshakeTimeout   patch.Optional[int]    `json:"tlsHandshakeTimeout"`
		MaxIdleCons           patch.Optional[int]    `json:"maxIdleCons"`
		MaxIdleConsPerHost    patch.Optional[int]    `json:"maxIdleConsPerHost"`
		MaxConsPerHost        patch.Optional[int]    `json:"maxConsPerHost"`
		ResponseHeaderTimeout patch.Optional[int]    `json:"responseHeaderTimeout"`
	}

	EnableRequest struct {
		ID string `param:"routeId" json:"-"`
	}

	DisableRequest struct {
		ID string `param:"routeId" json:"-"`
	}

	DeleteRequest struct {
		ID string `param:"routeId" json:"-"`
	}
)

func disambiguateIdentifier(raw string) (routeservice.GetCommand, error) {
	if strings.TrimSpace(raw) == "" {
		return routeservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "routeRef is required")
	}
	decoded, err := url.PathUnescape(raw)
	if err != nil {
		return routeservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid routeRef encoding")
	}
	if err := validationutil.ValidateUUIDv7(decoded); err == nil {
		id, _ := uuid.Parse(decoded)
		return routeservice.GetCommand{ID: &id}, nil
	}
	if err := validationutil.ValidatePath(decoded); err == nil {
		return routeservice.GetCommand{Path: &decoded}, nil
	}
	return routeservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid routeRef format")
}

func (r GetRequest) ToCommand() (routeservice.GetCommand, error) {
	return disambiguateIdentifier(r.RouteRef)
}

func (r ListRequest) ToCommand() (routeservice.ListCommand, error) {
	ids, err := uuidutil.ParseSlice(r.IDs)
	if err != nil {
		return routeservice.ListCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid routeIds format")
	}
	return routeservice.ListCommand{
		IDs:            ids,
		Paths:          r.Paths,
		TargetURLs:     r.TargetURLs,
		Enabled:        r.Enabled,
		Search:         r.Search,
		OrderField:     r.OrderField,
		OrderDirection: r.OrderDirection,
		PageSize:       r.PageSize,
		PageToken:      r.PageToken,
	}, nil
}

func (r CreateRequest) ToCommand() (routeservice.CreateCommand, error) {
	cmd := routeservice.CreateCommand{
		Path:                  r.Path,
		TargetURL:             r.TargetURL,
		IdleConnTimeout:       r.IdleConnTimeout,
		ExpectContinueTimeout: r.ExpectContinueTimeout,
		TLSHandshakeTimeout:   r.TLSHandshakeTimeout,
		MaxIdleCons:           r.MaxIdleCons,
		MaxIdleConsPerHost:    r.MaxIdleConsPerHost,
		MaxConsPerHost:        r.MaxConsPerHost,
		ResponseHeaderTimeout: r.ResponseHeaderTimeout,
	}
	for _, method := range r.Methods {
		cmd.Methods = append(cmd.Methods, method.ToCommand())
	}
	return cmd, nil
}

func (s MethodSpec) ToCommand() routeservice.MethodSpec {
	return routeservice.MethodSpec{
		Method:                 s.Method,
		MaxRequestPayloadBytes: s.MaxRequestPayloadBytes,
		RequestTimeoutMs:       s.RequestTimeoutMs,
		ResponseTimeoutMs:      s.ResponseTimeoutMs,
		RateLimitPerMinute:     s.RateLimitPerMinute,
		RequireAuthentication:  s.RequireAuthentication,
		AllowedAuthSchemes:     s.AllowedAuthSchemas,
		Metadata:               s.Metadata,
	}
}

func (r UpdateRequest) ToCommand() (routeservice.UpdateCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return routeservice.UpdateCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid routeId format")
	}
	return routeservice.UpdateCommand{
		ID:                    id,
		Path:                  r.Path,
		TargetURL:             r.TargetURL,
		IdleConnTimeout:       r.IdleConnTimeout,
		ExpectContinueTimeout: r.ExpectContinueTimeout,
		TLSHandshakeTimeout:   r.TLSHandshakeTimeout,
		MaxIdleCons:           r.MaxIdleCons,
		MaxIdleConsPerHost:    r.MaxIdleConsPerHost,
		MaxConsPerHost:        r.MaxConsPerHost,
		ResponseHeaderTimeout: r.ResponseHeaderTimeout,
	}, nil
}

func (r EnableRequest) ToCommand() (routeservice.EnableCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return routeservice.EnableCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid routeId format")
	}
	return routeservice.EnableCommand{ID: id}, nil
}

func (r DisableRequest) ToCommand() (routeservice.DisableCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return routeservice.DisableCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid routeId format")
	}
	return routeservice.DisableCommand{ID: id}, nil
}

func (r DeleteRequest) ToCommand() (routeservice.DeleteCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return routeservice.DeleteCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid routeId format")
	}
	return routeservice.DeleteCommand{ID: id}, nil
}
