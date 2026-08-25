/*
 * Copyright (c) 2026. Mikhail Kulik
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU Affero General Public License as published
 * by the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU Affero General Public License for more details.
 *
 * You should have received a copy of the GNU Affero General Public License
 * along with this program.  If not, see <https://www.gnu.org/licenses/>.
 */

package deployment

import appmodel "github.com/mikhail5545/wasmforge/internal/models/app"

type OrderField string

const (
	OrderFieldCreatedAt      OrderField = "created_at"
	OrderFieldUpdatedAt      OrderField = "updated_at"
	OrderFieldEnabled        OrderField = "enabled"
	OrderFieldExecutionPhase OrderField = "execution_phase"
	OrderFieldFailurePolicy  OrderField = "failure_policy"
	OrderFieldOrder          OrderField = "order"
	OrderFieldRevision       OrderField = "revision"
)

func (o OrderField) String() string {
	return string(o)
}

type GetRequest struct {
	ID string `json:"id"`
}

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

type CreateRequest struct {
	AppID                string         `json:"app_id"`
	AppType              appmodel.Type  `json:"app_type"`
	RouteID              string         `json:"route_id"`
	AppVersionID         *string        `json:"app_version_id,omitempty"`
	AppVersionConstraint string         `json:"app_version_constraint"`
	ExecutionPhase       ExecutionPhase `json:"execution_phase"`
	Order                int            `json:"order"`

	FailurePolicy   FailurePolicy    `json:"failure_policy"`
	FailureResponse *FailureResponse `json:"failure_response,omitempty"`

	Limits *ExecutionLimits `json:"limits,omitempty"`
	Config []byte           `json:"config,omitempty"`
}

type UpdateRequest struct {
	ID                   string          `json:"id"`
	AppType              appmodel.Type   `json:"app_type"`
	AppVersionConstraint *string         `json:"app_version_constraint,omitempty"`
	ExecutionPhase       *ExecutionPhase `json:"execution_phase,omitempty"`
	Order                *int            `json:"order,omitempty"`

	FailurePolicy   *FailurePolicy   `json:"failure_policy,omitempty"`
	FailureResponse *FailureResponse `json:"failure_response,omitempty"`

	Limits *ExecutionLimits `json:"limits,omitempty"`
	Config []byte           `json:"config,omitempty"`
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
