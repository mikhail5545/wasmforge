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
	"strings"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	versionmodel "github.com/mikhail5545/wasmforge/internal/models/app/version"
	versionservice "github.com/mikhail5545/wasmforge/internal/services/app/version"
	uuidutil "github.com/mikhail5545/wasmforge/internal/util/uuid"
	validationutil "github.com/mikhail5545/wasmforge/internal/util/validation"
)

type (
	GetRequest struct {
		AppRef     string `json:"-" param:"appRef"`
		VersionRef string `json:"-" param:"versionRef"`
	}

	ListRequest struct {
		AppRef            string                    `json:"-" param:"appRef"`
		IDs               []string                  `query:"ids"`
		ArtifactObjectIDs []string                  `query:"artifactObjectIds"`
		Kinds             []versionmodel.Kind       `query:"kinds"`
		Entrypoints       []versionmodel.Entrypoint `query:"entrypoints"`
		OrderField        versionmodel.OrderField   `query:"orderField"`
		OrderDirection    string                    `query:"orderDirection"`
		PageSize          int                       `query:"pageSize"`
		PageToken         string                    `query:"pageToken"`
	}

	CreateRequest struct {
		AppID            string                  `param:"appId" json:"-"`
		ArtifactObjectID string                  `json:"artifactObjectId"`
		Kind             versionmodel.Kind       `json:"kind"`
		Entrypoint       versionmodel.Entrypoint `json:"entrypoint"`
		Version          string                  `json:"version"`
	}

	DeleteRequest struct {
		ID    string `param:"versionId" json:"-"`
		AppId string `param:"appId" json:"-"`
	}
)

func (r GetRequest) ToCommand() (versionservice.GetCommand, error) {
	if strings.TrimSpace(r.AppRef) == "" || strings.TrimSpace(r.VersionRef) == "" {
		return versionservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "appRef and versionRef are required")
	}
	appID, appIDErr := uuid.Parse(r.AppRef)
	slugErr := validationutil.ValidateSlug(r.AppRef)
	if appIDErr != nil && slugErr != nil {
		return versionservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid appRef format")
	}

	versionID, versionIDErr := uuid.Parse(r.VersionRef)
	versionErr := validationutil.ValidateSemver(r.VersionRef)
	if versionIDErr != nil && versionErr != nil {
		return versionservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid versionRef format")
	}

	cmd := versionservice.GetCommand{}
	if appIDErr == nil {
		cmd.AppID = &appID
	} else {
		cmd.AppSlug = &r.AppRef
	}
	if versionIDErr == nil {
		cmd.VersionID = &versionID
	} else {
		cmd.Version = &r.VersionRef
	}
	return cmd, nil
}

func (r ListRequest) ToCommand() (versionservice.ListCommand, error) {
	ids, err := uuidutil.ParseSlice(r.IDs)
	if err != nil {
		return versionservice.ListCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid ids format")
	}
	appID, appIDErr := uuid.Parse(r.AppRef)
	slugErr := validationutil.ValidateSlug(r.AppRef)
	if appIDErr != nil && slugErr != nil {
		return versionservice.ListCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid appRef format")
	}
	artifactObjectIDs, err := uuidutil.ParseSlice(r.ArtifactObjectIDs)
	if err != nil {
		return versionservice.ListCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid artifactObjectIds format")
	}
	cmd := versionservice.ListCommand{
		IDs:               ids,
		ArtifactObjectIDs: artifactObjectIDs,
		Kinds:             r.Kinds,
		Entrypoints:       r.Entrypoints,
		OrderField:        r.OrderField,
		OrderDirection:    r.OrderDirection,
		PageSize:          r.PageSize,
		PageToken:         r.PageToken,
	}
	if appIDErr == nil {
		cmd.AppID = &appID
	} else {
		cmd.AppSlug = &r.AppRef
	}
	return cmd, nil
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
		return versionservice.DeleteCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid versionId format")
	}
	appID, err := uuid.Parse(r.AppId)
	if err != nil {
		return versionservice.DeleteCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid appId format")
	}
	return versionservice.DeleteCommand{
		ID:    id,
		AppID: appID,
	}, nil
}
