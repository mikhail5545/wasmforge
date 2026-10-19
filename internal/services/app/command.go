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
	"fmt"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/google/uuid"
	apprepo "github.com/mikhail5545/wasmforge/internal/database/app"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	"github.com/mikhail5545/wasmforge/internal/util/patch"
	validationutil "github.com/mikhail5545/wasmforge/internal/util/validation"
)

type (
	GetCommand struct {
		ID          *uuid.UUID
		Slug        *string
		ProjectID   *uuid.UUID
		ProjectSlug *string
	}

	ListCommand struct {
		ProjectID   *uuid.UUID
		ProjectSlug *string

		IDs      uuid.UUIDs
		Slugs    []string
		Statuses []appmodel.Status
		Types    []appmodel.Type
		Search   *string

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
		ID        uuid.UUID
		ProjectID uuid.UUID

		Slug           patch.Optional[string]
		RegenerateSlug bool
		Name           patch.Optional[string]
		Description    patch.Optional[string]
		Icon           patch.Optional[string]
		Metadata       patch.Optional[json.RawMessage]
	}

	ArchiveCommand struct {
		ID        uuid.UUID
		ProjectID uuid.UUID
	}

	RestoreCommand struct {
		ID        uuid.UUID
		ProjectID uuid.UUID
	}

	DeleteCommand struct {
		ID        uuid.UUID
		ProjectID uuid.UUID
	}
)

func (c GetCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.By(validationutil.ValidateUUIDv7), validation.When(
			c.Slug == nil, validation.Required,
		)),
		validation.Field(&c.Slug, validation.Length(2, 150), validation.By(validationutil.ValidateSlug), validation.When(
			c.ID == nil, validation.Required,
		)),
		validation.Field(&c.ProjectID, validation.By(validationutil.ValidateUUIDv7), validation.When(
			c.ProjectSlug == nil, validation.Required,
		)),
		validation.Field(&c.ProjectSlug, validation.Length(2, 150), validation.By(validationutil.ValidateSlug), validation.When(
			c.ProjectID == nil, validation.Required,
		)),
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
		validation.Field(&c.ProjectID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&c.Slug, validation.By(validationutil.ValidateOptional[string](validationutil.SlugRule(false)...))),
		validation.Field(&c.Name, validation.By(validationutil.ValidateOptional[string](validation.Length(1, 128)))),
		validation.Field(&c.Description, validation.By(validationutil.ValidateOptional[string](validation.Length(0, 3000)))),
		validation.Field(&c.Icon, validation.By(validationutil.ValidateOptional[string](validation.Length(0, 256)))),
	)
}

func (c ArchiveCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&c.ProjectID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
	)
}

func (c RestoreCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&c.ProjectID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
	)
}

func (c DeleteCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&c.ProjectID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
	)
}

func (c ListCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.IDs, validation.Each(validation.By(validationutil.ValidateUUIDv7))),
		validation.Field(&c.ProjectID, validation.By(validationutil.ValidateUUIDv7), validation.When(
			c.ProjectSlug == nil, validation.Required,
		)),
		validation.Field(&c.ProjectSlug, validation.Length(2, 150), validation.By(validationutil.ValidateSlug), validation.When(
			c.ProjectID == nil, validation.Required,
		)),
		validation.Field(&c.Search, validation.Length(0, 150)),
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

func (c GetCommand) resolveIdentifiers() ([]apprepo.FilterOption, error) {
	appIdentifier, err := resolveAppIdentifier(c.ID, c.Slug)
	if err != nil {
		return nil, err
	}

	projectIdentifier, err := resolveProjectIdentifier(c.ProjectID, c.ProjectSlug)
	if err != nil {
		return nil, err
	}

	return []apprepo.FilterOption{appIdentifier, projectIdentifier}, nil
}

func resolveAppIdentifier(id *uuid.UUID, slug *string) (apprepo.FilterOption, error) {
	if id != nil {
		return apprepo.WithIDs(*id), nil
	}
	if slug != nil {
		return apprepo.WithSlugs(*slug), nil
	}
	return nil, fmt.Errorf("either ID or slug must be provided")
}

func resolveProjectIdentifier(id *uuid.UUID, slug *string) (apprepo.FilterOption, error) {
	if id != nil {
		return apprepo.WithProjectIDs(*id), nil
	}
	if slug != nil {
		return apprepo.WithProjectSlugs(*slug), nil
	}
	return nil, fmt.Errorf("either project ID or project slug must be provided")
}
