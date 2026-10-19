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

package project

import (
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	projectmodel "github.com/mikhail5545/wasmforge/internal/models/project"
	projectservice "github.com/mikhail5545/wasmforge/internal/services/project"
	"github.com/mikhail5545/wasmforge/internal/util/patch"
	uuidutil "github.com/mikhail5545/wasmforge/internal/util/uuid"
	validationutil "github.com/mikhail5545/wasmforge/internal/util/validation"
)

type (
	GetRequest struct {
		ProjectRef string `param:"projectRef" json:"-"`
	}

	ListRequest struct {
		IDs            []string                `query:"ids"`
		Slugs          []string                `query:"slugs"`
		Statuses       []projectmodel.Status   `query:"statuses"`
		Search         *string                 `query:"search"`
		OrderField     projectmodel.OrderField `query:"orderField"`
		OrderDirection string                  `query:"orderDirection"`
		PageSize       int                     `query:"pageSize"`
		PageToken      string                  `query:"pageToken"`
	}

	CreateRequest struct {
		Name        string  `json:"name"`
		Slug        *string `json:"slug,omitempty"`
		Description *string `json:"description,omitempty"`
		Icon        *string `json:"icon,omitempty"`
	}

	UpdateRequest struct {
		ID             string                 `param:"projectId" json:"-"`
		Name           patch.Optional[string] `json:"name"`
		Slug           patch.Optional[string] `json:"slug"`
		RegenerateSlug bool                   `json:"regenerateSlug"`
		Description    patch.Optional[string] `json:"description"`
		Icon           patch.Optional[string] `json:"icon"`
	}

	ArchiveRequest struct {
		ID string `param:"projectId" json:"-"`
	}

	RestoreRequest struct {
		ID string `param:"projectId" json:"-"`
	}

	DeleteRequest struct {
		ID string `param:"projectId" json:"-"`
	}
)

func (r GetRequest) ToCommand() (projectservice.GetCommand, error) {
	return disambiguateIdentifier(r.ProjectRef)
}

func disambiguateIdentifier(raw string) (projectservice.GetCommand, error) {
	if strings.TrimSpace(raw) == "" {
		return projectservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "projectRef cannot be empty")
	}

	id, uuidErr := uuid.Parse(raw)
	if uuidErr == nil {
		return projectservice.GetCommand{ID: &id}, nil
	}

	slugErr := validationutil.ValidateSlug(raw)
	if slugErr == nil {
		return projectservice.GetCommand{Slug: &raw}, nil
	}

	return projectservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid projectRef format")
}

func (r ListRequest) ToCommand() (projectservice.ListCommand, error) {
	ids, err := uuidutil.ParseSlice(r.IDs)
	if err != nil {
		return projectservice.ListCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid ids format")
	}
	return projectservice.ListCommand{
		IDs:            ids,
		Slugs:          r.Slugs,
		Statuses:       r.Statuses,
		Search:         r.Search,
		OrderField:     r.OrderField,
		OrderDirection: r.OrderDirection,
		PageSize:       r.PageSize,
		PageToken:      r.PageToken,
	}, nil
}

func (r CreateRequest) ToCommand() (projectservice.CreateCommand, error) {
	return projectservice.CreateCommand{
		Name:        r.Name,
		Slug:        r.Slug,
		Description: r.Description,
		Icon:        r.Icon,
	}, nil
}

func (r UpdateRequest) ToCommand() (projectservice.UpdateCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return projectservice.UpdateCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid projectId format")
	}
	return projectservice.UpdateCommand{
		ID:             id,
		Name:           r.Name,
		Slug:           r.Slug,
		RegenerateSlug: r.RegenerateSlug,
		Description:    r.Description,
		Icon:           r.Icon,
	}, nil
}

func (r ArchiveRequest) ToCommand() (projectservice.ArchiveCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return projectservice.ArchiveCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid projectId format")
	}
	return projectservice.ArchiveCommand{
		ID: id,
	}, nil
}

func (r RestoreRequest) ToCommand() (projectservice.RestoreCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return projectservice.RestoreCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid projectId format")
	}
	return projectservice.RestoreCommand{
		ID: id,
	}, nil
}

func (r DeleteRequest) ToCommand() (projectservice.DeleteCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return projectservice.DeleteCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid projectId format")
	}
	return projectservice.DeleteCommand{
		ID: id,
	}, nil
}
