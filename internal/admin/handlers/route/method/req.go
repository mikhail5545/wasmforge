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

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	methodservice "github.com/mikhail5545/wasmforge/internal/services/route/method"
)

type (
	GetRequest struct {
		ID      *string `param:"id" json:"-"`
		RouteID *string `query:"routeId"`
		Method  *string `query:"method"`
	}

	ListRequest struct {
		RouteID string `query:"routeId"`
	}

	SetRequest struct {
		RouteID string `param:"routeId"`
		Methods []Spec `json:"methods,omitempty"`
	}

	Spec struct {
		Method                 string          `json:"method"`
		MaxRequestPayloadBytes *int64          `json:"maxRequestPayloadBytes,omitempty"`
		RequestTimeoutMs       *int            `json:"requestTimeoutMs,omitempty"`
		ResponseTimeoutMs      *int            `json:"responseTimeoutMs,omitempty"`
		RateLimitPerMinute     *int            `json:"rateLimitPerMinute,omitempty"`
		RequireAuthentication  bool            `json:"requireAuthentication"`
		AllowedAuthSchemes     json.RawMessage `json:"allowedAuthSchemes,omitempty"`
		Metadata               json.RawMessage `json:"metadata,omitempty"`
	}

	DeleteRequest struct {
		ID string `param:"id" json:"-"`
	}

	DeleteAllRequest struct {
		RouteID string `param:"routeId"`
	}
)

func (r GetRequest) ToCommand() (methodservice.GetCommand, error) {
	if r.ID != nil {
		id, err := uuid.Parse(*r.ID)
		if err != nil {
			return methodservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid id format")
		}
		return methodservice.GetCommand{ID: &id}, nil
	}
	if r.RouteID != nil && r.Method != nil {
		routeID, err := uuid.Parse(*r.RouteID)
		if err != nil {
			return methodservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid routeId format")
		}
		return methodservice.GetCommand{RouteID: &routeID, Method: r.Method}, nil
	}
	return methodservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "either id or both routeId and method must be provided")
}

func (r ListRequest) ToCommand() (methodservice.ListCommand, error) {
	routeID, err := uuid.Parse(r.RouteID)
	if err != nil {
		return methodservice.ListCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid routeId format")
	}
	return methodservice.ListCommand{RouteID: routeID}, nil
}

func (r SetRequest) ToCommand() (methodservice.SetCommand, error) {
	routeID, err := uuid.Parse(r.RouteID)
	if err != nil {
		return methodservice.SetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid routeId format")
	}
	cmd := methodservice.SetCommand{
		RouteID: routeID,
	}
	for _, method := range r.Methods {
		cmd.Methods = append(cmd.Methods, method.ToSpec())
	}
	return cmd, nil
}

func (s Spec) ToSpec() methodservice.Spec {
	return methodservice.Spec{
		Method:                 s.Method,
		MaxRequestPayloadBytes: s.MaxRequestPayloadBytes,
		RequestTimeoutMs:       s.RequestTimeoutMs,
		ResponseTimeoutMs:      s.ResponseTimeoutMs,
		RateLimitPerMinute:     s.RateLimitPerMinute,
		RequireAuthentication:  s.RequireAuthentication,
		AllowedAuthSchemes:     s.AllowedAuthSchemes,
		Metadata:               s.Metadata,
	}
}

func (r DeleteRequest) ToCommand() (methodservice.DeleteCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return methodservice.DeleteCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid id format")
	}
	return methodservice.DeleteCommand{ID: id}, nil
}

func (r DeleteAllRequest) ToCommand() (methodservice.DeleteAllCommand, error) {
	routeID, err := uuid.Parse(r.RouteID)
	if err != nil {
		return methodservice.DeleteAllCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid routeId format")
	}
	return methodservice.DeleteAllCommand{RouteID: routeID}, nil
}
