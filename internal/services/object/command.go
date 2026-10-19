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

package object

import (
	"mime/multipart"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/google/uuid"
	objectrepo "github.com/mikhail5545/wasmforge/internal/database/storage/object"
	serviceerrors "github.com/mikhail5545/wasmforge/internal/errors"
	objectmodel "github.com/mikhail5545/wasmforge/internal/models/storage/object"
	validationutil "github.com/mikhail5545/wasmforge/internal/util/validation"
)

type (
	GetCommand struct {
		ID          uuid.UUID
		ProjectID   *uuid.UUID
		ProjectSlug *string
	}

	ListCommand struct {
		ProjectID      *uuid.UUID
		ProjectSlug    *string
		IDs            uuid.UUIDs
		Search         *string
		OrderField     objectmodel.OrderField
		OrderDirection string
		PageSize       int
		PageToken      string
	}

	UploadCommand struct {
		Name string

		ProjectID uuid.UUID
		SizeBytes int64

		File *multipart.FileHeader
	}

	DeleteCommand struct {
		ID        uuid.UUID
		ProjectID uuid.UUID
	}
)

func (c GetCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&c.ProjectID, validation.By(validationutil.ValidateUUIDv7), validation.When(
			c.ProjectSlug == nil, validation.Required,
		)),
		validation.Field(&c.ProjectSlug, validation.Length(2, 150), validation.By(validationutil.ValidateSlug), validation.When(
			c.ProjectID == nil, validation.Required,
		)),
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
		validation.Field(&c.Search, validation.Length(0, 128)),
		validation.Field(&c.OrderField, validation.Required, validation.In(
			objectmodel.OrderFieldCreatedAt,
			objectmodel.OrderFieldSizeBytes,
			objectmodel.OrderFieldStatus,
		)),
		validation.Field(&c.OrderDirection, validation.Required, validation.In("asc", "desc", "ASC", "DESC")),
		validation.Field(&c.PageSize, validation.Required, validation.Min(1), validation.Max(100)),
	)
}

func (c UploadCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.Name, validation.Required, validation.Length(1, 128)),
		validation.Field(&c.ProjectID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&c.SizeBytes, validation.Required, validation.Min(int64(1))),
	)
}

func (c DeleteCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&c.ProjectID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
	)
}

func resolveProjectIdentifier(id *uuid.UUID, slug *string) (objectrepo.FilterOption, error) {
	if id != nil {
		return objectrepo.WithProjectIDs(*id), nil
	}
	if slug != nil {
		return objectrepo.WithProjectSlugs(*slug), nil
	}
	return nil, serviceerrors.NewValidationError("Either project ID or slug must be provided.")
}
