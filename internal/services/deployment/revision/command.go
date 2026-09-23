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
	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/google/uuid"
	revisionmodel "github.com/mikhail5545/wasmforge/internal/models/deployment/revision"
	validationutil "github.com/mikhail5545/wasmforge/internal/util/validation"
)

type (
	GetCommand struct {
		ID           uuid.UUID
		DeploymentID uuid.UUID
	}

	ListCommand struct {
		IDs            uuid.UUIDs
		DeploymentID   uuid.UUID
		Numbers        []uint64
		Actions        []revisionmodel.Action
		OrderField     revisionmodel.OrderField
		OrderDirection string
		PageSize       int
		PageToken      string
	}
)

func (c GetCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&c.DeploymentID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
	)
}

func (c ListCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.IDs, validation.Each(validation.By(validationutil.ValidateUUIDv7))),
		validation.Field(&c.DeploymentID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&c.Numbers, validation.Each(validation.Min(1))),
		validation.Field(&c.Actions, validation.Each(validation.In(
			revisionmodel.ActionCreated,
			revisionmodel.ActionDeleted,
			revisionmodel.ActionEnabled,
			revisionmodel.ActionDisabled,
			revisionmodel.ActionUpdated,
			revisionmodel.ActionRolledBack,
			revisionmodel.ActionRebuildCompensated,
		))),
		validation.Field(&c.OrderField, validation.Required, validation.In(
			revisionmodel.OrderFieldNumber,
			revisionmodel.OrderFieldCreatedAt,
			revisionmodel.OrderFieldAction,
		)),
		validation.Field(&c.OrderDirection, validation.Required, validation.In("asc", "desc", "ASC", "DESC")),
		validation.Field(&c.PageSize, validation.Required, validation.Min(1), validation.Max(100)),
	)
}
