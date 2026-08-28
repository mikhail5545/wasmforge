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

package app

import (
	"encoding/json"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/google/uuid"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	"github.com/mikhail5545/wasmforge/internal/util/patch"
	validationutil "github.com/mikhail5545/wasmforge/internal/util/validation"
)

type (
	GetCommand struct {
		ID        *uuid.UUID
		Slug      *string
		ProjectID *uuid.UUID
		Statuses  []appmodel.Status
	}

	ListCommand struct {
		IDs        uuid.UUIDs
		ProjectIDs uuid.UUIDs
		Slugs      []string
		Statuses   []appmodel.Status
		Types      []appmodel.Type

		OrderField     appmodel.OrderField
		OrderDirection string

		PageSize  int
		PageToken string
	}

	CreateCommand struct {
		ProjectID uuid.UUID

		Slug        *string
		Name        string
		Description *string
		Icon        *string
		Type        appmodel.Type
	}

	UpdateCommand struct {
		ID uuid.UUID

		Slug           patch.Optional[string]
		RegenerateSlug bool
		Name           patch.Optional[string]
		Description    patch.Optional[string]
		Icon           patch.Optional[string]
		Metadata       patch.Optional[json.RawMessage]
	}

	ArchiveCommand struct {
		ID uuid.UUID
	}

	RestoreCommand struct {
		ID uuid.UUID
	}

	DeleteCommand struct {
		ID uuid.UUID
	}
)

func (c GetCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.By(validationutil.ValidateUUIDv7), validation.When(
			c.Slug == nil || c.ProjectID == nil, validation.Required,
		)),
		validation.Field(&c.Slug, validation.Length(2, 150), validation.By(validationutil.ValidateSlug), validation.When(
			c.ID == nil, validation.Required,
		)),
		validation.Field(&c.ProjectID, validation.By(validationutil.ValidateUUIDv7), validation.When(
			c.ID == nil, validation.Required,
		)),
		validation.Field(c.Statuses, validation.Length(0, 2), validation.Each(validation.In(appmodel.StatusActive, appmodel.StatusArchived))),
	)
}

func (c CreateCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ProjectID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&c.Slug, validationutil.SlugRule(false)...),
		validation.Field(&c.Name, validation.Required, validation.Length(1, 128)),
		validation.Field(&c.Description, validation.Length(0, 3000)),
		validation.Field(&c.Icon, validation.Length(0, 256)),
		validation.Field(&c.Type, validation.In(appmodel.TypeApp, appmodel.TypePlugin)),
	)
}

func (c UpdateCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&c.Slug, validation.By(validationutil.ValidateOptional[string](validationutil.SlugRule(false)...))),
		validation.Field(&c.Name, validation.By(validationutil.ValidateOptional[string](validation.Length(1, 128)))),
		validation.Field(&c.Description, validation.By(validationutil.ValidateOptional[string](validation.Length(0, 3000)))),
		validation.Field(&c.Icon, validation.By(validationutil.ValidateOptional[string](validation.Length(0, 256)))),
	)
}

func (c ArchiveCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
	)
}

func (c RestoreCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
	)
}

func (c DeleteCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
	)
}

func (c ListCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.IDs, validation.Each(validation.By(validationutil.ValidateUUIDv7))),
		validation.Field(&c.ProjectIDs, validation.Each(validation.By(validationutil.ValidateUUIDv7))),
		validation.Field(&c.Slugs, validation.Each(validationutil.SlugRule(false)...)),
		validation.Field(&c.Statuses, validation.Length(0, 2), validation.Each(validation.In(appmodel.StatusActive, appmodel.StatusArchived))),
		validation.Field(&c.Types, validation.Each(validation.In(appmodel.TypeApp, appmodel.TypePlugin))),
		validation.Field(&c.OrderField, validation.In(
			appmodel.OrderFieldCreatedAt,
			appmodel.OrderFieldUpdatedAt,
			appmodel.OrderFieldName,
			appmodel.OrderFieldType,
			appmodel.OrderFieldStatus,
		)),
		validation.Field(&c.OrderDirection, validation.In("asc", "desc", "ASC", "DESC")),
		validation.Field(&c.PageSize, validation.Min(1), validation.Max(100)),
	)
}
