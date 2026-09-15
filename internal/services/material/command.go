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

package material

import (
	"mime/multipart"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/google/uuid"
	materialmodel "github.com/mikhail5545/wasmforge/internal/models/storage/crypto/material"
	validationutil "github.com/mikhail5545/wasmforge/internal/util/validation"
)

type (
	GetCommand struct {
		ID uuid.UUID
	}

	ListCommand struct {
		IDs        uuid.UUIDs
		ProjectIDs uuid.UUIDs
		KeyIDs     []string

		Kinds              []materialmodel.CryptoMaterialKind
		Encrypted          *bool
		HasPrivateMaterial *bool

		OrderField     materialmodel.OrderField
		OrderDirection string
		PageSize       int
		PageToken      string
	}

	UploadCommand struct {
		Name      string
		KeyID     *string
		ProjectID uuid.UUID

		Parts []UploadPart
	}

	UploadPart struct {
		Name      string
		SizeBytes int64
		File      *multipart.FileHeader
	}

	DeleteCommand struct {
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
		validation.Field(&c.ProjectIDs, validation.Each(validation.By(validationutil.ValidateUUIDv7))),
		validation.Field(&c.KeyIDs, validation.Each(validation.Length(3, 300))),
		validation.Field(&c.OrderField, validation.Required, validation.In(
			materialmodel.OrderFieldCreatedAt,
			materialmodel.OrderFieldName,
			materialmodel.OrderFieldKind,
			materialmodel.OrderFieldUpdatedAt,
		)),
		validation.Field(&c.OrderDirection, validation.Required, validation.In("asc", "desc", "ASC", "DESC")),
		validation.Field(&c.PageSize, validation.Required, validation.Min(1), validation.Max(100)),
	)
}

func (c UploadCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.Name, validation.Required, validation.Length(1, 300)),
		validation.Field(&c.KeyID, validation.Length(3, 300)),
		validation.Field(&c.ProjectID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&c.Parts, validation.Required, validation.Length(1, 30), validation.Each(validation.By(validateUploadPart))),
	)
}

func (c DeleteCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
	)
}

func validateUploadPart(value any) error {
	var part *UploadPart
	if err := validationutil.ExtractValue(&part, value); err != nil {
		return err
	}
	if part == nil {
		return nil
	}

	return validation.ValidateStruct(&part,
		validation.Field(&part.SizeBytes, validation.Required, validation.Min(1)),
		validation.Field(&part.Name, validation.Required, validation.Length(1, 300)),
	)
}
