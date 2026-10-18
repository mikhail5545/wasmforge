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
	"encoding/json"
	"net/http"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	deploymentmodel "github.com/mikhail5545/wasmforge/internal/models/deployment"
	deploymentservice "github.com/mikhail5545/wasmforge/internal/services/deployment"
	"github.com/mikhail5545/wasmforge/internal/util/patch"
	uuidutil "github.com/mikhail5545/wasmforge/internal/util/uuid"
)

type (
	GetRequest struct {
		ID string `param:"deploymentId"`
	}

	ListRequest struct {
		IDs           []string `query:"ids"`
		AppIDs        []string `query:"appIds"`
		RouteIDs      []string `query:"routeIds"`
		AppVersionIDs []string `query:"appVersionIds"`
		ProjectSlugs  []string `query:"projectSlugs"`

		ExecutionPhases []deploymentmodel.ExecutionPhase `query:"executionPhases"`
		FailurePolicies []deploymentmodel.FailurePolicy  `query:"failurePolicies"`

		Enabled *bool `query:"enabled"`

		OrderField     deploymentmodel.OrderField `query:"orderField"`
		OrderDirection string                     `query:"orderDirection"`

		PageSize  int    `query:"pageSize"`
		PageToken string `query:"pageToken"`
	}

	CreateRequest struct {
		AppID   string `json:"appId"`
		RouteID string `json:"routeId"`

		AppVersionID         *string                        `json:"appVersionId,omitempty"`
		AppVersionConstraint string                         `json:"appVersionConstraint"`
		ExecutionPhase       deploymentmodel.ExecutionPhase `json:"executionPhase"`
		Order                int                            `json:"order"`
		FailurePolicy        deploymentmodel.FailurePolicy  `json:"failurePolicy"`

		FailureResponse *CreateRequestFailureResponse `json:"failureResponse,omitempty"`
		ExecutionLimits *CreateRequestExecutionLimits `json:"executionLimits,omitempty"`
		Config          *json.RawMessage              `json:"config,omitempty"`
	}

	CreateRequestExecutionLimits struct {
		MaxMemoryBytes       *uint64 `json:"maxMemoryBytes,omitempty"`
		TimeoutMS            *uint64 `json:"timeoutMs,omitempty"`
		Fuel                 *uint64 `json:"fuel,omitempty"`
		MaxRequestBodyBytes  *uint64 `json:"maxRequestBodyBytes,omitempty"`
		MaxResponseBodyBytes *uint64 `json:"maxResponseBodyBytes,omitempty"`
		MaxHostCalls         *uint64 `json:"maxHostCalls,omitempty"`
		MaxConcurrency       *uint32 `json:"maxConcurrency,omitempty"`
	}

	CreateRequestFailureResponse struct {
		StatusCode int                 `json:"statusCode,omitempty"`
		Headers    map[string][]string `json:"headers,omitempty"`
		Body       json.RawMessage     `json:"body,omitempty"`
	}

	UpdateRequest struct {
		ID string `param:"deploymentId" json:"-"`

		AppVersionConstraint patch.Optional[string]                         `json:"appVersionConstraint"`
		ExecutionPhase       patch.Optional[deploymentmodel.ExecutionPhase] `json:"executionPhase"`
		Order                patch.Optional[int]                            `json:"order"`
		FailurePolicy        patch.Optional[deploymentmodel.FailurePolicy]  `json:"failurePolicy"`

		Config patch.Optional[json.RawMessage] `json:"config"`
	}

	EnableRequest struct {
		ID string `param:"deploymentId" json:"-"`
	}

	DisableRequest struct {
		ID string `param:"deploymentId" json:"-"`
	}

	DeleteRequest struct {
		ID string `param:"deploymentId" json:"-"`
	}

	RollbackRequest struct {
		ID         string `param:"deploymentId" json:"-"`
		RevisionID string `json:"revisionId"`
	}

	CreateOrReplaceExecutionLimitsRequest struct {
		ID string `json:"-" param:"deploymentId"`

		MaxMemoryBytes       *uint64 `json:"maxMemoryBytes,omitempty"`
		TimeoutMS            *uint64 `json:"timeoutMs,omitempty"`
		Fuel                 *uint64 `json:"fuel,omitempty"`
		MaxRequestBodyBytes  *uint64 `json:"maxRequestBodyBytes,omitempty"`
		MaxResponseBodyBytes *uint64 `json:"maxResponseBodyBytes,omitempty"`
		MaxHostCalls         *uint64 `json:"maxHostCalls,omitempty"`
		MaxConcurrency       *uint32 `json:"maxConcurrency,omitempty"`
	}

	CreateOrReplaceFailureResponseRequest struct {
		ID string `json:"-" param:"deploymentId"`

		StatusCode int                 `json:"statusCode"`
		Headers    map[string][]string `json:"headers,omitempty"`
		Body       json.RawMessage     `json:"body,omitempty"`
	}

	DeleteExecutionLimitsRequest struct {
		ID string `json:"-" param:"deploymentId"`
	}

	DeleteFailureResponseRequest struct {
		ID string `json:"-" param:"deploymentId"`
	}
)

func (r GetRequest) ToCommand() (deploymentservice.GetCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return deploymentservice.GetCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid deploymentId format")
	}
	return deploymentservice.GetCommand{ID: id}, nil
}

func (r ListRequest) ToCommand() (deploymentservice.ListCommand, error) {
	ids, err := uuidutil.ParseSlice(r.IDs)
	if err != nil {
		return deploymentservice.ListCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid ids format")
	}
	appIDs, err := uuidutil.ParseSlice(r.AppIDs)
	if err != nil {
		return deploymentservice.ListCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid appIds format")
	}
	routeIDs, err := uuidutil.ParseSlice(r.RouteIDs)
	if err != nil {
		return deploymentservice.ListCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid routeIds format")
	}
	appVersionIDs, err := uuidutil.ParseSlice(r.AppVersionIDs)
	if err != nil {
		return deploymentservice.ListCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid appVersionIds format")
	}

	return deploymentservice.ListCommand{
		IDs:             ids,
		AppIDs:          appIDs,
		RouteIDs:        routeIDs,
		AppVersionIDs:   appVersionIDs,
		ProjectSlugs:    r.ProjectSlugs,
		ExecutionPhases: r.ExecutionPhases,
		FailurePolicies: r.FailurePolicies,
		Enabled:         r.Enabled,
		OrderField:      r.OrderField,
		OrderDirection:  r.OrderDirection,
		PageSize:        r.PageSize,
		PageToken:       r.PageToken,
	}, nil
}

func (r CreateRequest) ToCommand() (deploymentservice.CreateCommand, error) {
	appID, err := uuid.Parse(r.AppID)
	if err != nil {
		return deploymentservice.CreateCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid appId format")
	}
	routeID, err := uuid.Parse(r.RouteID)
	if err != nil {
		return deploymentservice.CreateCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid routeId format")
	}
	var appVersionID *uuid.UUID
	if r.AppVersionID != nil {
		parsedAppVersionID, err := uuid.Parse(*r.AppVersionID)
		if err != nil {
			return deploymentservice.CreateCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid appVersionId format")
		}
		appVersionID = &parsedAppVersionID
	}

	return deploymentservice.CreateCommand{
		AppID:                appID,
		RouteID:              routeID,
		AppVersionID:         appVersionID,
		AppVersionConstraint: r.AppVersionConstraint,
		ExecutionPhase:       r.ExecutionPhase,
		Order:                r.Order,
		FailurePolicy:        r.FailurePolicy,
		FailureResponse:      r.FailureResponse.ToCommand(),
		ExecutionLimits:      r.ExecutionLimits.ToCommand(),
		Config:               r.Config,
	}, nil
}

func (r UpdateRequest) ToCommand() (deploymentservice.UpdateCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return deploymentservice.UpdateCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid deploymentId format")
	}

	return deploymentservice.UpdateCommand{
		ID:                   id,
		AppVersionConstraint: r.AppVersionConstraint,
		ExecutionPhase:       r.ExecutionPhase,
		Order:                r.Order,
		FailurePolicy:        r.FailurePolicy,
		Config:               r.Config,
	}, nil
}

func (r EnableRequest) ToCommand() (deploymentservice.EnableCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return deploymentservice.EnableCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid deploymentId format")
	}

	return deploymentservice.EnableCommand{ID: id}, nil
}

func (r DisableRequest) ToCommand() (deploymentservice.DisableCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return deploymentservice.DisableCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid deploymentId format")
	}

	return deploymentservice.DisableCommand{ID: id}, nil
}

func (r DeleteRequest) ToCommand() (deploymentservice.DeleteCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return deploymentservice.DeleteCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid deploymentId format")
	}

	return deploymentservice.DeleteCommand{ID: id}, nil
}

func (r RollbackRequest) ToCommand() (deploymentservice.RollbackCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return deploymentservice.RollbackCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid deploymentId format")
	}
	revisionID, err := uuid.Parse(r.RevisionID)
	if err != nil {
		return deploymentservice.RollbackCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid revisionId format")
	}

	return deploymentservice.RollbackCommand{
		ID:         id,
		RevisionID: revisionID,
	}, nil
}

func (r *CreateRequestFailureResponse) ToCommand() *deploymentservice.CreateCommandFailureResponse {
	if r == nil {
		return nil
	}

	return &deploymentservice.CreateCommandFailureResponse{
		StatusCode: r.StatusCode,
		Headers:    r.Headers,
		Body:       r.Body,
	}
}

func (r *CreateRequestExecutionLimits) ToCommand() *deploymentservice.CreateCommandExecutionLimits {
	if r == nil {
		return nil
	}

	return &deploymentservice.CreateCommandExecutionLimits{
		MaxMemoryBytes:       r.MaxMemoryBytes,
		TimeoutMS:            r.TimeoutMS,
		Fuel:                 r.Fuel,
		MaxRequestBodyBytes:  r.MaxRequestBodyBytes,
		MaxResponseBodyBytes: r.MaxResponseBodyBytes,
		MaxHostCalls:         r.MaxHostCalls,
		MaxConcurrency:       r.MaxConcurrency,
	}
}

func (r CreateOrReplaceExecutionLimitsRequest) ToCommand() (deploymentservice.CreateOrReplaceExecutionLimitsCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return deploymentservice.CreateOrReplaceExecutionLimitsCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid deploymentId format")
	}

	return deploymentservice.CreateOrReplaceExecutionLimitsCommand{
		ID:                   id,
		MaxMemoryBytes:       r.MaxMemoryBytes,
		TimeoutMS:            r.TimeoutMS,
		Fuel:                 r.Fuel,
		MaxRequestBodyBytes:  r.MaxRequestBodyBytes,
		MaxResponseBodyBytes: r.MaxResponseBodyBytes,
		MaxHostCalls:         r.MaxHostCalls,
		MaxConcurrency:       r.MaxConcurrency,
	}, nil
}

func (r CreateOrReplaceFailureResponseRequest) ToCommand() (deploymentservice.CreateOrReplaceFailureResponseCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return deploymentservice.CreateOrReplaceFailureResponseCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid deploymentId format")
	}

	return deploymentservice.CreateOrReplaceFailureResponseCommand{
		ID:         id,
		StatusCode: r.StatusCode,
		Headers:    r.Headers,
		Body:       r.Body,
	}, nil
}

func (r DeleteExecutionLimitsRequest) ToCommand() (deploymentservice.DeleteExecutionLimitsCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return deploymentservice.DeleteExecutionLimitsCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid deploymentId format")
	}

	return deploymentservice.DeleteExecutionLimitsCommand{ID: id}, nil
}

func (r DeleteFailureResponseRequest) ToCommand() (deploymentservice.DeleteFailureResponseCommand, error) {
	id, err := uuid.Parse(r.ID)
	if err != nil {
		return deploymentservice.DeleteFailureResponseCommand{}, echo.NewHTTPError(http.StatusBadRequest, "invalid deploymentId format")
	}

	return deploymentservice.DeleteFailureResponseCommand{ID: id}, nil
}
