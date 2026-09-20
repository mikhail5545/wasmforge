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

package material

import (
	"fmt"
	"mime/multipart"
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/mikhail5545/wasmforge/internal/admin/handlers/generic"
	materialservice "github.com/mikhail5545/wasmforge/internal/services/material"
)

type Handler struct {
	service *materialservice.Service
}

func New(service *materialservice.Service) *Handler {
	return &Handler{
		service: service,
	}
}

func (h *Handler) Get(c *echo.Context) error {
	return generic.Handle(c, func(req GetRequest) (materialservice.GetCommand, error) {
		return req.ToCommand()
	}, h.service.Get, http.StatusOK, "cryptoMaterial")
}

func (h *Handler) List(c *echo.Context) error {
	return generic.HandleList(c, func(req ListRequest) (materialservice.ListCommand, error) {
		return req.ToCommand()
	}, h.service.List, http.StatusOK, "cryptoMaterials")
}

func (h *Handler) Upload(c *echo.Context) error {
	entryCount := 1
	var files []*multipart.FileHeader
	for {
		file, err := c.FormFile(fmt.Sprintf("entry%d", entryCount))
		if err != nil {
			break
		}
		files = append(files, file)
		entryCount++
	}
	if len(files) == 0 {
		return echo.NewHTTPError(http.StatusBadRequest, "No files uploaded")
	}

	return generic.Handle(c, func(req UploadRequest) (materialservice.UploadCommand, error) {
		return req.ToCommand(files)
	}, h.service.Upload, http.StatusCreated, "cryptoMaterial")
}

func (h *Handler) Delete(c *echo.Context) error {
	return generic.HandleEmptyResponse(c, func(req DeleteRequest) (materialservice.DeleteCommand, error) {
		return req.ToCommand()
	}, h.service.Delete, http.StatusNoContent)
}
