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

package version

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	versionmodel "github.com/mikhail5545/wasmforge/internal/models/app/version"
	versionservice "github.com/mikhail5545/wasmforge/internal/services/app/version"
	uuidutil "github.com/mikhail5545/wasmforge/internal/util/uuid"
)

type (
	GetRequest struct {
		ID      *string `json:"id"`
		AppID   *string `query:"appId"`
		Version *string `query:"version"`
	}

	ListRequest struct {
		IDs               []string                  `query:"ids"`
		AppIDs            []string                  `query:"appIds"`
		ArtifactObjectIDs []string                  `query:"artifactObjectIds"`
		Kinds             []versionmodel.Kind       `query:"kinds"`
		Entrypoints       []versionmodel.Entrypoint `query:"entrypoints"`
		OrderField        versionmodel.OrderField   `query:"orderField"`
		OrderDirection    string                    `query:"orderDirection"`
		PageSize          int                       `query:"pageSize"`
		PageToken         string                    `query:"pageToken"`
	}

	CreateRequest struct {
		AppID            string                  `json:"appId"`
		ArtifactObjectID string                  `json:"artifactObjectId"`
		Kind             versionmodel.Kind       `json:"kind"`
		Entrypoint       versionmodel.Entrypoint `json:"entrypoint"`
		Version          string                  `json:"version"`
	}

	DeleteRequest struct {
		ID string `json:"id"`
	}
)

func (r GetRequest) ToCommand() (versionservice.GetCommand, error) {
	if r.ID != nil {
		id, err := uuid.Parse(*r.ID)
		if err != nil {
			return versionservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid id format")
		}
		return versionservice.GetCommand{
			ID: &id,
		}, nil
	}
	if r.AppID != nil && r.Version != nil {
		appID, err := uuid.Parse(*r.AppID)
		if err != nil {
			return versionservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid appId format")
		}
		return versionservice.GetCommand{
			AppID:   &appID,
			Version: r.Version,
		}, nil
	}
	return versionservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "either id or both appId and version must be provided")
}

func (r ListRequest) ToCommand() (versionservice.ListCommand, error) {
	ids, err := uuidutil.ParseSlice(r.IDs)
	if err != nil {
		return versionservice.ListCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid ids format")
	}
	appIDs, err := uuidutil.ParseSlice(r.AppIDs)
	if err != nil {
		return versionservice.ListCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid appIds format")
	}
	artifactObjectIDs, err := uuidutil.ParseSlice(r.ArtifactObjectIDs)
	if err != nil {
		return versionservice.ListCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid artifactObjectIds format")
	}
	return versionservice.ListCommand{
		IDs:               ids,
		AppIDs:            appIDs,
		ArtifactObjectIDs: artifactObjectIDs,
		Kinds:             r.Kinds,
		Entrypoints:       r.Entrypoints,
		OrderField:        r.OrderField,
		OrderDirection:    r.OrderDirection,
		PageSize:          r.PageSize,
		PageToken:         r.PageToken,
	}, nil
}

func (r CreateRequest) ToCommand() (versionservice.CreateCommand, error) {
	appID, err := uuid.Parse(r.AppID)
	if err != nil {
		return versionservice.CreateCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid appId format")
	}
	artifactObjectID, err := uuid.Parse(r.ArtifactObjectID)
	if err != nil {
		return versionservice.CreateCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid artifactObjectId format")
	}
	return versionservice.CreateCommand{
		AppID:            appID,
		ArtifactObjectID: artifactObjectID,
		Kind:             r.Kind,
		Entrypoint:       r.Entrypoint,
		Version:          r.Version,
	}, nil
}

func (r DeleteRequest) ToCommand() (versionservice.DeleteCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return versionservice.DeleteCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid id format")
	}
	return versionservice.DeleteCommand{
		ID: id,
	}, nil
}
