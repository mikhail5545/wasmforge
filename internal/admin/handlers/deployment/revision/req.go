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

package revision

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	revisionmodel "github.com/mikhail5545/wasmforge/internal/models/deployment/revision"
	revisionservice "github.com/mikhail5545/wasmforge/internal/services/deployment/revision"
	uuidutil "github.com/mikhail5545/wasmforge/internal/util/uuid"
)

type (
	GetRequest struct {
		ID           string `param:"revisionId" json:"-"`
		DeploymentID string `param:"deploymentId" json:"-"`
	}

	ListRequest struct {
		DeploymentID   string                   `param:"deploymentId" json:"-"`
		IDs            []string                 `query:"ids"`
		Numbers        []uint64                 `query:"numbers"`
		Actions        []revisionmodel.Action   `query:"actions"`
		OrderField     revisionmodel.OrderField `query:"orderField"`
		OrderDirection string                   `query:"orderDirection"`
		PageSize       int                      `query:"pageSize"`
		PageToken      string                   `query:"pageToken"`
	}
)

func (r GetRequest) ToCommand() (revisionservice.GetCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return revisionservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid revisionId format")
	}
	deploymentID, err := uuid.Parse(r.DeploymentID)
	if err != nil {
		return revisionservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid deploymentId format")
	}
	return revisionservice.GetCommand{
		ID:           id,
		DeploymentID: deploymentID,
	}, nil
}

func (r ListRequest) ToCommand() (revisionservice.ListCommand, error) {
	ids, err := uuidutil.ParseSlice(r.IDs)
	if err != nil {
		return revisionservice.ListCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid ids format")
	}
	deploymentID, err := uuid.Parse(r.DeploymentID)
	if err != nil {
		return revisionservice.ListCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid deploymentId format")
	}
	return revisionservice.ListCommand{
		IDs:            ids,
		DeploymentID:   deploymentID,
		Numbers:        r.Numbers,
		Actions:        r.Actions,
		OrderField:     r.OrderField,
		OrderDirection: r.OrderDirection,
		PageSize:       r.PageSize,
		PageToken:      r.PageToken,
	}, nil
}
