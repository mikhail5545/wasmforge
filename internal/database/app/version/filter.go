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
	"strings"

	"github.com/google/uuid"
	versionmodel "github.com/mikhail5545/wasmforge/internal/models/app/version"
	stringsutil "github.com/mikhail5545/wasmforge/internal/util/strings"
	uuidutil "github.com/mikhail5545/wasmforge/internal/util/uuid"
)

type filter struct {
	IDs               uuid.UUIDs
	AppIDs            uuid.UUIDs
	AppSlugs          []string
	ArtifactObjectIDs uuid.UUIDs
	Versions          []string
	ProjectIDs        uuid.UUIDs

	Entrypoints []versionmodel.Entrypoint
	Kinds       []versionmodel.Kind

	Preloads []Preload

	ForceBatch bool

	OrderField     versionmodel.OrderField
	OrderDirection string

	PageSize  int
	PageToken string
}

type FilterOption func(*filter)

func WithIDs(ids ...uuid.UUID) FilterOption {
	return func(f *filter) {
		f.IDs = uuidutil.OmitEmpty(ids)
	}
}

func WithAppIDs(ids ...uuid.UUID) FilterOption {
	return func(f *filter) {
		f.AppIDs = uuidutil.OmitEmpty(ids)
	}
}

func WithAppSlugs(slugs ...string) FilterOption {
	return func(f *filter) {
		f.AppSlugs = stringsutil.OmitEmpty(slugs)
	}
}

func WithArtifactObjectIDs(ids ...uuid.UUID) FilterOption {
	return func(f *filter) {
		f.ArtifactObjectIDs = uuidutil.OmitEmpty(ids)
	}
}

func WithPreloads(preloads ...Preload) FilterOption {
	return func(f *filter) {
		f.Preloads = stringsutil.OmitEmpty(preloads)
	}
}

func WithProjectIDs(ids ...uuid.UUID) FilterOption {
	return func(f *filter) {
		f.ProjectIDs = uuidutil.OmitEmpty(ids)
	}
}

func WithVersions(versions ...string) FilterOption {
	return func(f *filter) {
		f.Versions = stringsutil.OmitEmpty(versions)
	}
}

func WithKinds(kinds ...versionmodel.Kind) FilterOption {
	return func(f *filter) {
		f.Kinds = stringsutil.OmitEmpty(kinds)
	}
}

func WithForceBatch() FilterOption {
	return func(f *filter) {
		f.ForceBatch = true
	}
}

func WithEntrypoints(entrypoints ...versionmodel.Entrypoint) FilterOption {
	return func(f *filter) {
		f.Entrypoints = stringsutil.OmitEmpty(entrypoints)
	}
}

func WithOrder(field versionmodel.OrderField, direction string) FilterOption {
	return func(f *filter) {
		f.OrderField = field
		f.OrderDirection = strings.ToUpper(direction)
	}
}

func WithPagination(pageSize int, pageToken string) FilterOption {
	return func(f *filter) {
		f.PageSize = pageSize
		f.PageToken = pageToken
	}
}

func newFilter(opts ...FilterOption) *filter {
	f := &filter{}
	for _, opt := range opts {
		opt(f)
	}
	return f
}

func (f *filter) hasSingleID() bool {
	return len(f.IDs) == 1
}

func (f *filter) hasAppIDAndVersion() bool {
	return len(f.AppIDs) == 1 && len(f.Versions) == 1
}

func (f *filter) hasAnyID() bool {
	return len(f.IDs) > 0 || len(f.AppIDs) > 0 || len(f.ArtifactObjectIDs) > 0 || len(f.ProjectIDs) > 0
}
