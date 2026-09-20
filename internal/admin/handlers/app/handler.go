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

package app

import (
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/mikhail5545/wasmforge/internal/admin/handlers/generic"
	appservice "github.com/mikhail5545/wasmforge/internal/services/app"
)

type Handler struct {
	service *appservice.Service
}

func New(service *appservice.Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Get(c *echo.Context) error {
	return generic.Handle(c, func(req GetRequest) (appservice.GetCommand, error) {
		return req.ToCommand()
	}, h.service.Get, http.StatusOK, "app")
}

func (h *Handler) List(c *echo.Context) error {
	return generic.HandleList(c, func(req ListRequest) (appservice.ListCommand, error) {
		return req.ToCommand()
	}, h.service.List, http.StatusOK, "apps")
}

func (h *Handler) Create(c *echo.Context) error {
	return generic.Handle(c, func(req CreateRequest) (appservice.CreateCommand, error) {
		return req.ToCommand()
	}, h.service.Create, http.StatusCreated, "app")
}

func (h *Handler) Update(c *echo.Context) error {
	return generic.Handle(c, func(req UpdateRequest) (appservice.UpdateCommand, error) {
		return req.ToCommand()
	}, h.service.Update, http.StatusOK, "app")
}

func (h *Handler) Archive(c *echo.Context) error {
	return generic.Handle(c, func(req ArchiveRequest) (appservice.ArchiveCommand, error) {
		return req.ToCommand()
	}, h.service.Archive, http.StatusOK, "app")
}

func (h *Handler) Restore(c *echo.Context) error {
	return generic.Handle(c, func(req RestoreRequest) (appservice.RestoreCommand, error) {
		return req.ToCommand()
	}, h.service.Restore, http.StatusOK, "app")
}

func (h *Handler) Delete(c *echo.Context) error {
	return generic.HandleEmptyResponse(c, func(req DeleteRequest) (appservice.DeleteCommand, error) {
		return req.ToCommand()
	}, h.service.Delete, http.StatusNoContent)
}
