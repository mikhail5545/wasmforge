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

	"github.com/labstack/echo/v5"
	"github.com/mikhail5545/wasmforge/internal/admin/handlers/generic"
	authservice "github.com/mikhail5545/wasmforge/internal/services/route/auth"
)

type Handler struct {
	service *authservice.Service
}

func New(service *authservice.Service) *Handler {
	return &Handler{
		service: service,
	}
}

func (h *Handler) Get(c *echo.Context) error {
	return generic.Handle(c, func(req GetRequest) (authservice.GetCommand, error) {
		return req.ToCommand()
	}, h.service.Get, http.StatusOK, "auth")
}

func (h *Handler) Create(c *echo.Context) error {
	return generic.Handle(c, func(req CreateRequest) (authservice.CreateCommand, error) {
		return req.ToCommand()
	}, h.service.Create, http.StatusCreated, "auth")
}

func (h *Handler) Update(c *echo.Context) error {
	return generic.Handle(c, func(req UpdateRequest) (authservice.UpdateCommand, error) {
		return req.ToCommand()
	}, h.service.Update, http.StatusOK, "auth")
}

func (h *Handler) Enable(c *echo.Context) error {
	return generic.Handle(c, func(req EnableRequest) (authservice.EnableCommand, error) {
		return req.ToCommand()
	}, h.service.Enable, http.StatusOK, "auth")
}

func (h *Handler) Disable(c *echo.Context) error {
	return generic.Handle(c, func(req DisableRequest) (authservice.DisableCommand, error) {
		return req.ToCommand()
	}, h.service.Disable, http.StatusOK, "auth")
}

func (h *Handler) Delete(c *echo.Context) error {
	return generic.HandleEmptyResponse(c, func(req DeleteRequest) (authservice.DeleteCommand, error) {
		return req.ToCommand()
	}, h.service.Delete, http.StatusNoContent)
}
