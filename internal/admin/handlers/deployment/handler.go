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

package deployment

import (
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/mikhail5545/wasmforge/internal/admin/handlers/generic"
	deploymentservice "github.com/mikhail5545/wasmforge/internal/services/deployment"
)

type Handler struct {
	service *deploymentservice.Service
}

func New(service *deploymentservice.Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Get(c *echo.Context) error {
	return generic.Handle(c, func(req GetRequest) (deploymentservice.GetCommand, error) {
		return req.ToCommand()
	}, h.service.Get, http.StatusOK, "deployment")
}

func (h *Handler) Create(c *echo.Context) error {
	return generic.Handle(c, func(req CreateRequest) (deploymentservice.CreateCommand, error) {
		return req.ToCommand()
	}, h.service.Create, http.StatusCreated, "deployment")
}

func (h *Handler) List(c *echo.Context) error {
	return generic.HandleList(c, func(req ListRequest) (deploymentservice.ListCommand, error) {
		return req.ToCommand()
	}, h.service.List, http.StatusOK, "deployments")
}

func (h *Handler) Update(c *echo.Context) error {
	return generic.Handle(c, func(req UpdateRequest) (deploymentservice.UpdateCommand, error) {
		return req.ToCommand()
	}, h.service.Update, http.StatusOK, "deployment")
}

func (h *Handler) Enable(c *echo.Context) error {
	return generic.Handle(c, func(req EnableRequest) (deploymentservice.EnableCommand, error) {
		return req.ToCommand()
	}, h.service.Enable, http.StatusOK, "deployment")
}

func (h *Handler) Disable(c *echo.Context) error {
	return generic.Handle(c, func(req DisableRequest) (deploymentservice.DisableCommand, error) {
		return req.ToCommand()
	}, h.service.Disable, http.StatusOK, "deployment")
}

func (h *Handler) Delete(c *echo.Context) error {
	return generic.HandleEmptyResponse(c, func(req DeleteRequest) (deploymentservice.DeleteCommand, error) {
		return req.ToCommand()
	}, h.service.Delete, http.StatusNoContent)
}

func (h *Handler) Rollback(c *echo.Context) error {
	return generic.Handle(c, func(req RollbackRequest) (deploymentservice.RollbackCommand, error) {
		return req.ToCommand()
	}, h.service.Rollback, http.StatusOK, "deployment")
}

func (h *Handler) CreateOrReplaceExecutionLimits(c *echo.Context) error {
	return generic.Handle(c, func(req CreateOrReplaceExecutionLimitsRequest) (deploymentservice.CreateOrReplaceExecutionLimitsCommand, error) {
		return req.ToCommand()
	}, h.service.CreateOrReplaceExecutionLimits, http.StatusOK, "deployment")
}

func (h *Handler) CreateOrReplaceFailureResponse(c *echo.Context) error {
	return generic.Handle(c, func(req CreateOrReplaceFailureResponseRequest) (deploymentservice.CreateOrReplaceFailureResponseCommand, error) {
		return req.ToCommand()
	}, h.service.CreateOrReplaceFailureResponse, http.StatusOK, "deployment")
}

func (h *Handler) DeleteFailureResponse(c *echo.Context) error {
	return generic.Handle(c, func(req DeleteFailureResponseRequest) (deploymentservice.DeleteFailureResponseCommand, error) {
		return req.ToCommand()
	}, h.service.DeleteFailureResponse, http.StatusOK, "deployment")
}

func (h *Handler) DeleteExecutionLimits(c *echo.Context) error {
	return generic.Handle(c, func(req DeleteExecutionLimitsRequest) (deploymentservice.DeleteExecutionLimitsCommand, error) {
		return req.ToCommand()
	}, h.service.DeleteExecutionLimits, http.StatusOK, "deployment")
}
