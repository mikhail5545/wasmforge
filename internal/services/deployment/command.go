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

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/google/uuid"
	deploymentmodel "github.com/mikhail5545/wasmforge/internal/models/deployment"
	"github.com/mikhail5545/wasmforge/internal/util/patch"
	validationutil "github.com/mikhail5545/wasmforge/internal/util/validation"
)

type (
	GetCommand struct {
		ID uuid.UUID
	}

	ListCommand struct {
		IDs           uuid.UUIDs
		AppIDs        uuid.UUIDs
		RouteIDs      uuid.UUIDs
		AppVersionIDs uuid.UUIDs
		ProjectSlugs  []string

		ExecutionPhases []deploymentmodel.ExecutionPhase
		FailurePolicies []deploymentmodel.FailurePolicy

		Enabled *bool

		OrderField     deploymentmodel.OrderField
		OrderDirection string

		PageSize  int
		PageToken string
	}

	CreateCommand struct {
		AppID                uuid.UUID
		RouteID              uuid.UUID
		AppVersionID         *uuid.UUID
		AppVersionConstraint string
		ExecutionPhase       deploymentmodel.ExecutionPhase
		Order                int
		FailurePolicy        deploymentmodel.FailurePolicy

		FailureResponse *CreateCommandFailureResponse
		ExecutionLimits *CreateCommandExecutionLimits
		Config          *json.RawMessage
	}

	CreateCommandFailureResponse struct {
		StatusCode int
		Headers    http.Header
		Body       json.RawMessage
	}

	CreateCommandExecutionLimits struct {
		MaxMemoryBytes       *uint64
		TimeoutMS            *uint64
		Fuel                 *uint64
		MaxRequestBodyBytes  *uint64
		MaxResponseBodyBytes *uint64
		MaxHostCalls         *uint64
		MaxConcurrency       *uint32
	}

	UpdateCommand struct {
		ID uuid.UUID

		AppVersionConstraint patch.Optional[string]
		ExecutionPhase       patch.Optional[deploymentmodel.ExecutionPhase]
		Order                patch.Optional[int]
		FailurePolicy        patch.Optional[deploymentmodel.FailurePolicy]

		Config patch.Optional[json.RawMessage]
	}

	EnableCommand struct {
		ID uuid.UUID
	}

	DisableCommand struct {
		ID uuid.UUID
	}

	DeleteCommand struct {
		ID uuid.UUID
	}

	RollbackCommand struct {
		ID         uuid.UUID
		RevisionID uuid.UUID
	}

	CreateOrReplaceExecutionLimitsCommand struct {
		ID uuid.UUID

		MaxMemoryBytes       *uint64
		TimeoutMS            *uint64
		Fuel                 *uint64
		MaxRequestBodyBytes  *uint64
		MaxResponseBodyBytes *uint64
		MaxHostCalls         *uint64
		MaxConcurrency       *uint32
	}

	CreateOrReplaceFailureResponseCommand struct {
		ID uuid.UUID

		StatusCode int
		Headers    http.Header
		Body       json.RawMessage
	}

	DeleteExecutionLimitsCommand struct {
		ID uuid.UUID
	}

	DeleteFailureResponseCommand struct {
		ID uuid.UUID
	}
)

func (c GetCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
	)
}

func (c ListCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.IDs, validation.Each(validation.By(validationutil.ValidateUUIDv7))),
		validation.Field(&c.AppIDs, validation.Each(validation.By(validationutil.ValidateUUIDv7))),
		validation.Field(&c.RouteIDs, validation.Each(validation.By(validationutil.ValidateUUIDv7))),
		validation.Field(&c.AppVersionIDs, validation.Each(validation.By(validationutil.ValidateUUIDv7))),
		validation.Field(&c.ProjectSlugs, validation.Each(validationutil.SlugRule(false)...)),
		validation.Field(&c.ExecutionPhases, validation.Each(validation.In(deploymentmodel.AllExecutionPhases))),
		validation.Field(&c.FailurePolicies, validation.Each(validation.In(deploymentmodel.AllFailurePolicies))),
		validation.Field(&c.OrderField, validation.Required, validation.In(
			deploymentmodel.OrderFieldCreatedAt,
			deploymentmodel.OrderFieldUpdatedAt,
			deploymentmodel.OrderFieldEnabled,
			deploymentmodel.OrderFieldExecutionPhase,
			deploymentmodel.OrderFieldFailurePolicy,
			deploymentmodel.OrderFieldOrder,
		)),
		validation.Field(&c.OrderDirection, validation.Required, validation.In("asc", "desc", "ASC", "DESC")),
		validation.Field(&c.PageSize, validation.Min(1), validation.Max(100)),
	)
}

func (c CreateCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.AppID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&c.RouteID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&c.AppVersionConstraint, validation.Required, validation.By(validationutil.ValidateSemverConstraint)),
		validation.Field(&c.AppVersionID, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&c.Order, validation.Required, validation.Min(0)),
		validation.Field(&c.ExecutionPhase, validation.Required, validation.In(deploymentmodel.AllExecutionPhases)),
		validation.Field(&c.FailurePolicy, validation.Required, validation.In(deploymentmodel.AllFailurePolicies)),
		validation.Field(&c.ExecutionLimits, validation.By(validateExecutionLimits)),
		validation.Field(&c.FailureResponse, validation.By(validateFailureResponse)),
	)
}

func validateFailureResponse(value any) error {
	var response *CreateCommandFailureResponse
	if err := validationutil.ExtractValue(&response, value); err != nil {
		return err
	}
	return validation.ValidateStruct(response,
		validation.Field(&response.StatusCode, validation.Min(100), validation.Max(599)),
		validation.Field(&response.Body, validation.Length(0, 1024*1024)),
	)
}

func validateExecutionLimits(value any) error {
	var limits *CreateCommandExecutionLimits
	if err := validationutil.ExtractValue(&limits, value); err != nil {
		return err
	}
	return validation.ValidateStruct(limits,
		validation.Field(&limits.MaxMemoryBytes, validation.Min(65536)),
		validation.Field(&limits.TimeoutMS, validation.Min(0)),
		validation.Field(&limits.Fuel, validation.Min(0)),
		validation.Field(&limits.MaxRequestBodyBytes, validation.Min(0)),
		validation.Field(&limits.MaxResponseBodyBytes, validation.Min(0)),
		validation.Field(&limits.MaxHostCalls, validation.Min(0)),
		validation.Field(&limits.MaxConcurrency, validation.Min(0)),
	)
}

func (c UpdateCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&c.AppVersionConstraint, validation.By(validationutil.ValidateSemverConstraint)),
		validation.Field(&c.ExecutionPhase, validation.In(deploymentmodel.AllExecutionPhases)),
		validation.Field(&c.Order, validation.Min(0)),
		validation.Field(&c.FailurePolicy, validation.In(deploymentmodel.AllFailurePolicies)),
	)
}

func (c EnableCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
	)
}

func (c DisableCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
	)
}

func (c DeleteCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
	)
}

func (c RollbackCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&c.RevisionID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
	)
}

func (c CreateOrReplaceExecutionLimitsCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&c.MaxMemoryBytes, validation.Min(65536)),
		validation.Field(&c.TimeoutMS, validation.Min(0)),
		validation.Field(&c.Fuel, validation.Min(0)),
		validation.Field(&c.MaxRequestBodyBytes, validation.Min(0)),
		validation.Field(&c.MaxResponseBodyBytes, validation.Min(0)),
		validation.Field(&c.MaxHostCalls, validation.Min(0)),
		validation.Field(&c.MaxConcurrency, validation.Min(0)),
	)
}

func (c CreateOrReplaceFailureResponseCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&c.StatusCode, validation.Min(100), validation.Max(599)),
		validation.Field(&c.Body, validation.Length(0, 1024*1024)),
	)
}

func (c DeleteExecutionLimitsCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
	)
}

func (c DeleteFailureResponseCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
	)
}
