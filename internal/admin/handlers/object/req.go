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
	"mime/multipart"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	objectmodel "github.com/mikhail5545/wasmforge/internal/models/storage/object"
	objectservice "github.com/mikhail5545/wasmforge/internal/services/object"
	uuidutil "github.com/mikhail5545/wasmforge/internal/util/uuid"
	validationutil "github.com/mikhail5545/wasmforge/internal/util/validation"
)

type (
	GetRequest struct {
		ID         string `json:"-" param:"objectId"`
		ProjectRef string `json:"-" param:"projectRef"`
	}

	ListRequest struct {
		ProjectRef     string                 `json:"-" param:"projectRef"`
		IDs            []string               `query:"ids"`
		OrderField     objectmodel.OrderField `query:"orderField"`
		Search         *string                `query:"search"`
		OrderDirection string                 `query:"orderDirection"`
		PageSize       int                    `query:"pageSize"`
		PageToken      string                 `query:"pageToken"`
	}

	UploadRequest struct {
		ProjectID string `json:"-" param:"projectId"`
		Name      string `json:"name"`
		SizeBytes int64  `json:"sizeBytes"`
	}

	DeleteRequest struct {
		ID        string `json:"-" param:"objectId"`
		ProjectID string `json:"-" param:"projectId"`
	}
)

func (r GetRequest) ToCommand() (objectservice.GetCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return objectservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "Invalid objectId format")
	}
	if strings.TrimSpace(r.ProjectRef) == "" {
		return objectservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "projectRef is required")
	}
	uid, uidErr := uuid.Parse(r.ProjectRef)
	slugErr := validationutil.ValidateSlug(r.ProjectRef)
	if uidErr != nil && slugErr != nil {
		return objectservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "Invalid projectRef format")
	}
	cmd := objectservice.GetCommand{
		ID: id,
	}
	if uidErr == nil {
		cmd.ProjectID = &uid
	} else {
		cmd.ProjectSlug = &r.ProjectRef
	}
	return cmd, nil
}

func (r ListRequest) ToCommand() (objectservice.ListCommand, error) {
	ids, err := uuidutil.ParseSlice(r.IDs)
	if err != nil {
		return objectservice.ListCommand{}, echo.NewHTTPError(http.StatusBadRequest, "Invalid ids format")
	}
	if strings.TrimSpace(r.ProjectRef) == "" {
		return objectservice.ListCommand{}, echo.NewHTTPError(http.StatusBadRequest, "projectRef is required")
	}
	uid, uidErr := uuid.Parse(r.ProjectRef)
	slugErr := validationutil.ValidateSlug(r.ProjectRef)
	if uidErr != nil && slugErr != nil {
		return objectservice.ListCommand{}, echo.NewHTTPError(http.StatusBadRequest, "Invalid projectRef format")
	}
	cmd := objectservice.ListCommand{
		IDs:            ids,
		Search:         r.Search,
		OrderField:     r.OrderField,
		OrderDirection: r.OrderDirection,
		PageSize:       r.PageSize,
		PageToken:      r.PageToken,
	}
	if uidErr == nil {
		cmd.ProjectID = &uid
	} else {
		cmd.ProjectSlug = &r.ProjectRef
	}
	return cmd, nil
}

func (r UploadRequest) ToCommand(fileHeader *multipart.FileHeader) (objectservice.UploadCommand, error) {
	projectID, err := uuid.Parse(r.ProjectID)
	if err != nil {
		return objectservice.UploadCommand{}, echo.NewHTTPError(http.StatusBadRequest, "Invalid projectId format")
	}
	return objectservice.UploadCommand{
		Name:      r.Name,
		ProjectID: projectID,
		SizeBytes: r.SizeBytes,
		File:      fileHeader,
	}, nil
}

func (r DeleteRequest) ToCommand() (objectservice.DeleteCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return objectservice.DeleteCommand{}, echo.NewHTTPError(http.StatusBadRequest, "Invalid id format")
	}
	projectID, err := uuid.Parse(r.ProjectID)
	if err != nil {
		return objectservice.DeleteCommand{}, echo.NewHTTPError(http.StatusBadRequest, "Invalid projectId format")
	}
	return objectservice.DeleteCommand{
		ID:        id,
		ProjectID: projectID,
	}, nil
}
