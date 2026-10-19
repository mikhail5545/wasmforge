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
	"strings"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	appservice "github.com/mikhail5545/wasmforge/internal/services/app"
	"github.com/mikhail5545/wasmforge/internal/util/patch"
	uuidutil "github.com/mikhail5545/wasmforge/internal/util/uuid"
	validationutil "github.com/mikhail5545/wasmforge/internal/util/validation"
)

type (
	GetRequest struct {
		AppRef     string `param:"appRef" json:"-"`
		ProjectRef string `param:"projectRef" json:"-"`
	}

	ListRequest struct {
		ProjectRef     string              `param:"projectRef" json:"-"`
		IDs            []string            `query:"ids" json:"-"`
		Slugs          []string            `query:"slugs" json:"-"`
		Statuses       []appmodel.Status   `query:"statuses" json:"-"`
		Types          []appmodel.Type     `query:"types" json:"-"`
		Search         *string             `query:"search" json:"-"`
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
		ID             string                          `param:"appId" json:"-"`
		ProjectID      string                          `param:"projectId" json:"-"`
		Slug           patch.Optional[string]          `json:"slug,omitempty"`
		Name           patch.Optional[string]          `json:"name,omitempty"`
		Description    patch.Optional[string]          `json:"description,omitempty"`
		Icon           patch.Optional[string]          `json:"icon,omitempty"`
		RegenerateSlug bool                            `json:"regenerateSlug,omitempty"`
		Metadata       patch.Optional[json.RawMessage] `json:"metadata,omitempty"`
	}

	ArchiveRequest struct {
		ID        string `param:"appId" json:"-"`
		ProjectID string `param:"projectId" json:"-"`
	}

	RestoreRequest struct {
		ID        string `param:"appId" json:"-"`
		ProjectID string `param:"projectId" json:"-"`
	}

	DeleteRequest struct {
		ID        string `param:"appId" json:"-"`
		ProjectID string `param:"projectId" json:"-"`
	}
)

func (r GetRequest) ToCommand() (appservice.GetCommand, error) {
	return resolveGetRequest(r.AppRef, r.ProjectRef)
}

func resolveGetRequest(appRef, projectRef string) (appservice.GetCommand, error) {
	if strings.TrimSpace(appRef) == "" || strings.TrimSpace(projectRef) == "" {
		return appservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "both appRef and projectRef must be provided")
	}
	appId, appUidErr := uuid.Parse(appRef)
	appSlugErr := validationutil.ValidateSlug(appRef)
	if appUidErr != nil && appSlugErr != nil {
		return appservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "appRef must be a valid UUID or slug")
	}
	projectId, projectUidErr := uuid.Parse(projectRef)
	projectSlugErr := validationutil.ValidateSlug(projectRef)
	if projectUidErr != nil && projectSlugErr != nil {
		return appservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "projectRef must be a valid UUID or slug")
	}

	cmd := appservice.GetCommand{}
	if appUidErr == nil {
		cmd.ID = &appId
	} else {
		cmd.Slug = &appRef
	}
	if projectUidErr == nil {
		cmd.ProjectID = &projectId
	} else {
		cmd.ProjectSlug = &projectRef
	}
	return cmd, nil
}

func (r ListRequest) ToCommand() (appservice.ListCommand, error) {
	ids, err := uuidutil.ParseSlice(r.IDs)
	if err != nil {
		return appservice.ListCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid ids format")
	}
	if strings.TrimSpace(r.ProjectRef) == "" {
		return appservice.ListCommand{}, echo.NewHTTPError(http.StatusBadRequest, "projectRef must be provided")
	}

	projectId, projectUidErr := uuid.Parse(r.ProjectRef)
	projectSlugErr := validationutil.ValidateSlug(r.ProjectRef)
	if projectUidErr != nil && projectSlugErr != nil {
		return appservice.ListCommand{}, echo.NewHTTPError(http.StatusBadRequest, "projectRef must be a valid UUID or slug")
	}

	cmd := appservice.ListCommand{
		IDs:            ids,
		Slugs:          r.Slugs,
		Statuses:       r.Statuses,
		Types:          r.Types,
		Search:         r.Search,
		OrderField:     r.OrderField,
		OrderDirection: r.OrderDirection,
		PageSize:       r.PageSize,
		PageToken:      r.PageToken,
	}
	if projectUidErr == nil {
		cmd.ProjectID = &projectId
	} else {
		cmd.ProjectSlug = &r.ProjectRef
	}
	return cmd, nil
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
	appId, err := uuid.Parse(r.ID)
	if err != nil {
		return appservice.UpdateCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid appId format")
	}
	projectId, err := uuid.Parse(r.ProjectID)
	if err != nil {
		return appservice.UpdateCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid projectId format")
	}
	return appservice.UpdateCommand{
		ID:             appId,
		ProjectID:      projectId,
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
		return appservice.ArchiveCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid appId format")
	}
	projectId, err := uuid.Parse(r.ProjectID)
	if err != nil {
		return appservice.ArchiveCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid projectId format")
	}
	return appservice.ArchiveCommand{ID: id, ProjectID: projectId}, nil
}

func (r RestoreRequest) ToCommand() (appservice.RestoreCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return appservice.RestoreCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid appId format")
	}
	projectId, err := uuid.Parse(r.ProjectID)
	if err != nil {
		return appservice.RestoreCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid projectId format")
	}
	return appservice.RestoreCommand{ID: id, ProjectID: projectId}, nil
}

func (r DeleteRequest) ToCommand() (appservice.DeleteCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return appservice.DeleteCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid appId format")
	}
	projectId, err := uuid.Parse(r.ProjectID)
	if err != nil {
		return appservice.DeleteCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid projectId format")
	}
	return appservice.DeleteCommand{ID: id, ProjectID: projectId}, nil
}
