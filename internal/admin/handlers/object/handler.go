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

package object

import (
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/mikhail5545/wasmforge/internal/admin/handlers/generic"
	objectservice "github.com/mikhail5545/wasmforge/internal/services/object"
)

type Handler struct {
	service *objectservice.Service
}

func New(service *objectservice.Service) *Handler {
	return &Handler{
		service: service,
	}
}

func (h *Handler) Get(c *echo.Context) error {
	return generic.Handle(c, func(req GetRequest) (objectservice.GetCommand, error) {
		return req.ToCommand()
	}, h.service.Get, http.StatusOK, "artifactObject")
}

func (h *Handler) List(c *echo.Context) error {
	return generic.HandleList(c, func(req ListRequest) (objectservice.ListCommand, error) {
		return req.ToCommand()
	}, h.service.List, http.StatusOK, "artifactObjects")
}

func (h *Handler) Upload(c *echo.Context) error {
	file, err := c.FormFile("artifact")
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Missing artifact file")
	}

	return generic.Handle(c, func(req UploadRequest) (objectservice.UploadCommand, error) {
		return req.ToCommand(file)
	}, h.service.Upload, http.StatusOK, "artifactObject")
}

func (h *Handler) Delete(c *echo.Context) error {
	return generic.HandleEmptyResponse(c, func(req DeleteRequest) (objectservice.DeleteCommand, error) {
		return req.ToCommand()
	}, h.service.Delete, http.StatusNoContent)
}
