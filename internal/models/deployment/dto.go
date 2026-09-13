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

	"github.com/mikhail5545/wasmforge/internal/util/patch"
)

type FailureResponseHeaders struct {
	Headers http.Header `json:"headers"`
}

type OrderField string

const (
	OrderFieldCreatedAt      OrderField = "created_at"
	OrderFieldUpdatedAt      OrderField = "updated_at"
	OrderFieldEnabled        OrderField = "enabled"
	OrderFieldExecutionPhase OrderField = "execution_phase"
	OrderFieldFailurePolicy  OrderField = "failure_policy"
	OrderFieldOrder          OrderField = "order"
)

func (o OrderField) String() string {
	return string(o)
}

type GetRequest struct {
	ID string `json:"id"`
}

type (
	CreateRequest struct {
		AppID                string         `json:"appId"`
		RouteID              string         `json:"routeId"`
		AppVersionID         *string        `json:"appVersionId,omitempty"`
		AppVersionConstraint string         `json:"appVersionConstraint"`
		ExecutionPhase       ExecutionPhase `json:"executionPhase"`
		Order                int            `json:"order"`
		FailurePolicy        FailurePolicy  `json:"failurePolicy"`

		ExecutionLimits *CreateRequestExecutionLimits `json:"executionLimits,omitempty"`
		FailureResponse *CreateRequestFailureResponse `json:"failureResponse,omitempty"`

		Config *json.RawMessage `json:"config,omitempty"`
	}

	CreateRequestFailureResponse struct {
		StatusCode *int                    `json:"statusCode,omitempty"`
		Headers    *FailureResponseHeaders `json:"headers,omitempty"`
		Body       *string                 `json:"body,omitempty"`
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

	UpdateRequest struct {
		ID string `json:"-" param:"id"`

		AppVersionConstraint patch.Optional[string]         `json:"appVersionConstraint"`
		ExecutionPhase       patch.Optional[ExecutionPhase] `json:"executionPhase"`
		Order                patch.Optional[int]            `json:"order"`
		FailurePolicy        patch.Optional[FailurePolicy]  `json:"failurePolicy"`

		Config patch.Optional[json.RawMessage] `json:"config"`
	}
)

type ListRequest struct {
	IDs           []string `query:"ids"`
	AppIDs        []string `query:"app_ids"`
	RouteIDs      []string `query:"route_ids"`
	AppVersionIDs []string `query:"app_version_ids"`

	ExecutionPhases []ExecutionPhase `query:"execution_phases"`
	FailurePolicies []FailurePolicy  `query:"failure_policies"`

	Enabled *bool `query:"enabled"`

	OrderField     OrderField `query:"order_field"`
	OrderDirection string     `query:"order_direction"`

	PageSize  int    `query:"page_size"`
	PageToken string `query:"page_token"`
}

type EnableRequest struct {
	ID string `param:"id"`
}

type DisableRequest struct {
	ID string `param:"id"`
}

type DeleteRequest struct {
	ID string `param:"id"`
}

type RollbackRequest struct {
	ID             string `param:"id"`
	RevisionNumber uint64 `json:"revision_number"`
}
