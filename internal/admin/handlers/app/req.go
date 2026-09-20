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
	"encoding/json"
	"net/http"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	appservice "github.com/mikhail5545/wasmforge/internal/services/app"
	"github.com/mikhail5545/wasmforge/internal/util/patch"
	uuidutil "github.com/mikhail5545/wasmforge/internal/util/uuid"
)

type (
	GetRequest struct {
		ID        *string `param:"id" json:"-"`
		Slug      *string `query:"slug" json:"-"`
		ProjectID *string `query:"projectId" json:"-"`
	}

	ListRequest struct {
		IDs            []string            `query:"ids" json:"-"`
		ProjectIDs     []string            `query:"projectIds" json:"-"`
		Slugs          []string            `query:"slugs" json:"-"`
		Statuses       []appmodel.Status   `query:"statuses" json:"-"`
		Types          []appmodel.Type     `query:"types" json:"-"`
		OrderField     appmodel.OrderField `query:"orderField" json:"-"`
		OrderDirection string              `query:"orderDirection" json:"-"`
		PageSize       int                 `query:"pageSize" json:"-"`
		PageToken      string              `query:"pageToken" json:"-"`
	}

	CreateRequest struct {
		ProjectID   string        `param:"projectId" json:"-"`
		Slug        *string       `json:"slug,omitempty"`
		Name        string        `json:"name"`
		Description *string       `json:"description,omitempty"`
		Icon        *string       `json:"icon,omitempty"`
		Type        appmodel.Type `json:"type"`
	}

	UpdateRequest struct {
		ID             string                          `param:"id" json:"-"`
		Slug           patch.Optional[string]          `json:"slug,omitempty"`
		Name           patch.Optional[string]          `json:"name,omitempty"`
		Description    patch.Optional[string]          `json:"description,omitempty"`
		Icon           patch.Optional[string]          `json:"icon,omitempty"`
		RegenerateSlug bool                            `json:"regenerateSlug,omitempty"`
		Metadata       patch.Optional[json.RawMessage] `json:"metadata,omitempty"`
	}

	ArchiveRequest struct {
		ID string `param:"id" json:"-"`
	}

	RestoreRequest struct {
		ID string `param:"id" json:"-"`
	}

	DeleteRequest struct {
		ID string `param:"id" json:"-"`
	}
)

func (r GetRequest) ToCommand() (appservice.GetCommand, error) {
	if r.ID != nil {
		id, err := uuid.Parse(*r.ID)
		if err != nil {
			return appservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid id format")
		}
		return appservice.GetCommand{ID: &id}, nil
	}
	if r.Slug != nil && r.ProjectID != nil {
		projectID, err := uuid.Parse(*r.ProjectID)
		if err != nil {
			return appservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid projectId format")
		}
		return appservice.GetCommand{Slug: r.Slug, ProjectID: &projectID}, nil
	}
	return appservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "either id or both slug and projectId must be provided")
}

func (r ListRequest) ToCommand() (appservice.ListCommand, error) {
	ids, err := uuidutil.ParseSlice(r.IDs)
	if err != nil {
		return appservice.ListCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid ids format")
	}
	projectIDs, err := uuidutil.ParseSlice(r.ProjectIDs)
	if err != nil {
		return appservice.ListCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid projectIds format")
	}
	return appservice.ListCommand{
		IDs:            ids,
		ProjectIDs:     projectIDs,
		Slugs:          r.Slugs,
		Statuses:       r.Statuses,
		Types:          r.Types,
		OrderField:     r.OrderField,
		OrderDirection: r.OrderDirection,
		PageSize:       r.PageSize,
		PageToken:      r.PageToken,
	}, nil
}

func (r CreateRequest) ToCommand() (appservice.CreateCommand, error) {
	projectID, err := uuid.Parse(r.ProjectID)
	if err != nil {
		return appservice.CreateCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid projectId format")
	}
	return appservice.CreateCommand{
		ProjectID:   projectID,
		Slug:        r.Slug,
		Name:        r.Name,
		Description: r.Description,
		Icon:        r.Icon,
		Type:        r.Type,
	}, nil
}

func (r UpdateRequest) ToCommand() (appservice.UpdateCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return appservice.UpdateCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid id format")
	}
	return appservice.UpdateCommand{
		ID:             id,
		Slug:           r.Slug,
		Name:           r.Name,
		Description:    r.Description,
		Icon:           r.Icon,
		RegenerateSlug: r.RegenerateSlug,
		Metadata:       r.Metadata,
	}, nil
}

func (r ArchiveRequest) ToCommand() (appservice.ArchiveCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return appservice.ArchiveCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid id format")
	}
	return appservice.ArchiveCommand{ID: id}, nil
}

func (r RestoreRequest) ToCommand() (appservice.RestoreCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return appservice.RestoreCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid id format")
	}
	return appservice.RestoreCommand{ID: id}, nil
}

func (r DeleteRequest) ToCommand() (appservice.DeleteCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return appservice.DeleteCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid id format")
	}
	return appservice.DeleteCommand{ID: id}, nil
}
