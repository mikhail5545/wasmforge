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

package version

import (
	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/google/uuid"
	versionrepo "github.com/mikhail5545/wasmforge/internal/database/app/version"
	serviceerrors "github.com/mikhail5545/wasmforge/internal/errors"
	versionmodel "github.com/mikhail5545/wasmforge/internal/models/app/version"
	validationutil "github.com/mikhail5545/wasmforge/internal/util/validation"
)

type (
	GetCommand struct {
		AppID     *uuid.UUID
		AppSlug   *string
		VersionID *uuid.UUID
		Version   *string
	}

	ListCommand struct {
		AppID   *uuid.UUID
		AppSlug *string

		Versions          []string
		IDs               uuid.UUIDs
		ArtifactObjectIDs uuid.UUIDs

		Kinds       []versionmodel.Kind
		Entrypoints []versionmodel.Entrypoint

		OrderField     versionmodel.OrderField
		OrderDirection string

		PageSize  int
		PageToken string
	}

	CreateCommand struct {
		AppID            uuid.UUID
		ArtifactObjectID uuid.UUID

		Kind       versionmodel.Kind
		Entrypoint versionmodel.Entrypoint

		Version string
	}

	DeleteCommand struct {
		ID    uuid.UUID
		AppID uuid.UUID
	}
)

func (c GetCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.VersionID, validation.By(validationutil.ValidateUUIDv7), validation.When(
			c.Version == nil, validation.Required,
		)),
		validation.Field(&c.Version, validation.By(validationutil.ValidateSemver), validation.When(
			c.VersionID == nil, validation.Required,
		)),
		validation.Field(&c.AppID, validation.By(validationutil.ValidateUUIDv7), validation.When(
			c.AppSlug == nil, validation.Required,
		)),
		validation.Field(&c.AppSlug, validation.Length(2, 150), validation.By(validationutil.ValidateSlug), validation.When(
			c.AppID == nil, validation.Required,
		)),
	)
}

func (c ListCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.IDs, validation.Each(validation.By(validationutil.ValidateUUIDv7))),
		validation.Field(&c.AppID, validation.By(validationutil.ValidateUUIDv7), validation.When(
			c.AppSlug == nil, validation.Required,
		)),
		validation.Field(&c.AppSlug, validation.Length(2, 150), validation.By(validationutil.ValidateSlug), validation.When(
			c.AppID == nil, validation.Required,
		)),
		validation.Field(&c.ArtifactObjectIDs, validation.Each(validation.By(validationutil.ValidateUUIDv7))),
		validation.Field(&c.Kinds, validation.Each(validation.In(versionmodel.KindApp, versionmodel.KindPlugin))),
		validation.Field(&c.Entrypoints, validation.Each(validation.In(
			versionmodel.EntrypointAfterAuth,
			versionmodel.EntrypointBeforeAuth,
			versionmodel.EntrypointBeforeUpstream,
			versionmodel.EntrypointAfterUpstream,
			versionmodel.EntrypointOnRequest,
			versionmodel.EntrypointOnResponse,
			versionmodel.EntrypointOnError,
			versionmodel.EntrypointTerminal,
		))),
		validation.Field(&c.OrderField, validation.Required, validation.In(
			versionmodel.OrderFieldCreatedAt,
			versionmodel.OrderFieldUpdatedAt,
			versionmodel.OrderFieldVersion,
		)),
		validation.Field(&c.OrderDirection, validation.Required, validation.In("asc", "desc", "ASC", "DESC")),
		validation.Field(&c.PageSize, validation.Required, validation.Min(1), validation.Max(100)),
	)
}

func (c CreateCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.AppID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&c.ArtifactObjectID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&c.Kind, validation.Required, validation.In(versionmodel.KindApp, versionmodel.KindPlugin)),
		validation.Field(&c.Entrypoint, validation.Required, validation.In(
			versionmodel.EntrypointAfterAuth,
			versionmodel.EntrypointBeforeAuth,
			versionmodel.EntrypointBeforeUpstream,
			versionmodel.EntrypointAfterUpstream,
			versionmodel.EntrypointOnRequest,
			versionmodel.EntrypointOnResponse,
			versionmodel.EntrypointOnError,
			versionmodel.EntrypointTerminal,
		)),
		validation.Field(&c.Version, validation.Required, validation.By(validationutil.ValidateSemver)),
	)
}

func (c DeleteCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.ID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&c.AppID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
	)
}

func (c GetCommand) resolveIdentifiers() ([]versionrepo.FilterOption, error) {
	appId, err := resolveAppIdentifier(c.AppID, c.AppSlug)
	if err != nil {
		return nil, err
	}

	versionId, err := resolveVersionIdentifier(c.VersionID, c.Version)
	if err != nil {
		return nil, err
	}

	return []versionrepo.FilterOption{appId, versionId}, nil
}

func resolveAppIdentifier(id *uuid.UUID, slug *string) (versionrepo.FilterOption, error) {
	if id != nil {
		return versionrepo.WithAppIDs(*id), nil
	}
	if slug != nil {
		return versionrepo.WithAppSlugs(*slug), nil
	}
	return nil, serviceerrors.NewValidationError("either app ID or slug must be provided", nil)
}

func resolveVersionIdentifier(id *uuid.UUID, version *string) (versionrepo.FilterOption, error) {
	if id != nil {
		return versionrepo.WithIDs(*id), nil
	}
	if version != nil {
		return versionrepo.WithVersions(*version), nil
	}
	return nil, serviceerrors.NewValidationError("either version ID or version string must be provided", nil)
}
