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
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/mikhail5545/wasmforge/internal/admin/handlers/generic"
	methodservice "github.com/mikhail5545/wasmforge/internal/services/route/method"
)

type Handler struct {
	service *methodservice.Service
}

func New(service *methodservice.Service) *Handler {
	return &Handler{
		service: service,
	}
}

func (h *Handler) Get(c *echo.Context) error {
	return generic.Handle(c, func(req GetRequest) (methodservice.GetCommand, error) {
		return req.ToCommand()
	}, h.service.Get, http.StatusOK, "method")
}

func (h *Handler) List(c *echo.Context) error {
	var req ListRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid request payload")
	}
	cmd, err := req.ToCommand()
	if err != nil {
		return err
	}
	methods, err := h.service.List(c.Request().Context(), cmd)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"methods": methods})
}

func (h *Handler) Set(c *echo.Context) error {
	var req SetRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid request payload")
	}
	cmd, err := req.ToCommand()
	if err != nil {
		return err
	}
	methods, err := h.service.Set(c.Request().Context(), cmd)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"methods": methods})
}

func (h *Handler) Delete(c *echo.Context) error {
	return generic.HandleEmptyResponse(c, func(req DeleteRequest) (methodservice.DeleteCommand, error) {
		return req.ToCommand()
	}, h.service.Delete, http.StatusNoContent)
}

func (h *Handler) DeleteAll(c *echo.Context) error {
	return generic.HandleEmptyResponse(c, func(req DeleteAllRequest) (methodservice.DeleteAllCommand, error) {
		return req.ToCommand()
	}, h.service.DeleteAll, http.StatusNoContent)
}
