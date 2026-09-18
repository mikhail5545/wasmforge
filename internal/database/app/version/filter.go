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

package version

import (
	"github.com/google/uuid"
	versionmodel "github.com/mikhail5545/wasmforge/internal/models/app/version"
	stringsutil "github.com/mikhail5545/wasmforge/internal/util/strings"
	uuidutil "github.com/mikhail5545/wasmforge/internal/util/uuid"
)

type filter struct {
	IDs               uuid.UUIDs
	AppIDs            uuid.UUIDs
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

func WithArtifactObjectIDs(ids ...uuid.UUID) FilterOption {
	return func(f *filter) {
		f.ArtifactObjectIDs = uuidutil.OmitEmpty(ids)
	}
}

func WithPreloads(preloads ...Preload) FilterOption {
	return func(f *filter) {
		f.Preloads = preloads
	}
}

func WithProjectIDs(ids ...uuid.UUID) FilterOption {
	return func(f *filter) {
		f.ProjectIDs = uuidutil.OmitEmpty(ids)
	}
}

func WithVersions(versions ...string) FilterOption {
	return func(f *filter) {
		f.Versions = stringsutil.Clean(versions)
	}
}

func WithKinds(kinds ...versionmodel.Kind) FilterOption {
	return func(f *filter) {
		f.Kinds = kinds
	}
}

func WithForceBatch() FilterOption {
	return func(f *filter) {
		f.ForceBatch = true
	}
}

func WithEntrypoints(entrypoints ...versionmodel.Entrypoint) FilterOption {
	return func(f *filter) {
		f.Entrypoints = entrypoints
	}
}

func WithOrder(field versionmodel.OrderField, direction string) FilterOption {
	return func(f *filter) {
		f.OrderField = field
		f.OrderDirection = direction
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
