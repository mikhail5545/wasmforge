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
	"mime/multipart"
	"net/http"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	materialmodel "github.com/mikhail5545/wasmforge/internal/models/storage/crypto/material"
	materialservice "github.com/mikhail5545/wasmforge/internal/services/material"
	uuidutil "github.com/mikhail5545/wasmforge/internal/util/uuid"
)

type (
	GetRequest struct {
		ID string `json:"-" param:"id"`
	}

	ListRequest struct {
		IDs                []string                           `query:"ids"`
		ProjectIDs         []string                           `query:"projectIds"`
		KeyIDs             []string                           `query:"keyIds"`
		Kinds              []materialmodel.CryptoMaterialKind `query:"kinds"`
		Encrypted          *bool                              `query:"encrypted"`
		HasPrivateMaterial *bool                              `query:"hasPrivateMaterial"`
		OrderField         materialmodel.OrderField           `query:"orderField"`
		OrderDirection     string                             `query:"orderDirection"`
		PageSize           int                                `query:"pageSize"`
		PageToken          string                             `query:"pageToken"`
	}

	UploadRequest struct {
		Name      string  `json:"name"`
		KeyID     *string `json:"keyId,omitempty"`
		ProjectID string  `json:"projectId"`
	}

	DeleteRequest struct {
		ID string `json:"-" param:"id"`
	}
)

func (r GetRequest) ToCommand() (materialservice.GetCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return materialservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "Invalid id format")
	}
	return materialservice.GetCommand{
		ID: id,
	}, nil
}

func (r ListRequest) ToCommand() (materialservice.ListCommand, error) {
	ids, err := uuidutil.ParseSlice(r.IDs)
	if err != nil {
		return materialservice.ListCommand{}, echo.NewHTTPError(http.StatusBadRequest, "Invalid ids format")
	}
	projectIDs, err := uuidutil.ParseSlice(r.ProjectIDs)
	if err != nil {
		return materialservice.ListCommand{}, echo.NewHTTPError(http.StatusBadRequest, "Invalid projectIds format")
	}
	return materialservice.ListCommand{
		IDs:                ids,
		ProjectIDs:         projectIDs,
		KeyIDs:             r.KeyIDs,
		Kinds:              r.Kinds,
		Encrypted:          r.Encrypted,
		HasPrivateMaterial: r.HasPrivateMaterial,
		OrderField:         r.OrderField,
		OrderDirection:     r.OrderDirection,
		PageSize:           r.PageSize,
		PageToken:          r.PageToken,
	}, nil
}

func (r UploadRequest) ToCommand(files []*multipart.FileHeader) (materialservice.UploadCommand, error) {
	projectID, err := uuid.Parse(r.ProjectID)
	if err != nil {
		return materialservice.UploadCommand{}, echo.NewHTTPError(http.StatusBadRequest, "Invalid projectId format")
	}
	return materialservice.UploadCommand{
		Name:      r.Name,
		KeyID:     r.KeyID,
		ProjectID: projectID,
		Files:     files,
	}, nil
}

func (r DeleteRequest) ToCommand() (materialservice.DeleteCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return materialservice.DeleteCommand{}, echo.NewHTTPError(http.StatusBadRequest, "Invalid id format")
	}
	return materialservice.DeleteCommand{
		ID: id,
	}, nil
}
