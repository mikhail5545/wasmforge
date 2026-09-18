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

package app

import (
	"github.com/google/uuid"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	stringsutil "github.com/mikhail5545/wasmforge/internal/util/strings"
	uuidutil "github.com/mikhail5545/wasmforge/internal/util/uuid"
)

type filter struct {
	IDs        uuid.UUIDs
	Slugs      []string
	ProjectIDs uuid.UUIDs

	Statuses []appmodel.Status
	Types    []appmodel.Type
	Fields   []string

	ForceBatch bool

	OrderField     appmodel.OrderField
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

func WithSlugs(slugs ...string) FilterOption {
	return func(f *filter) {
		f.Slugs = stringsutil.Clean(slugs)
	}
}

func WithProjectIDs(projectIDs ...uuid.UUID) FilterOption {
	return func(f *filter) {
		f.ProjectIDs = uuidutil.OmitEmpty(projectIDs)
	}
}

func WithStatuses(statuses ...appmodel.Status) FilterOption {
	return func(f *filter) {
		f.Statuses = statuses
	}
}

func WithTypes(types ...appmodel.Type) FilterOption {
	return func(f *filter) {
		f.Types = types
	}
}

func WithForceBatch() FilterOption {
	return func(f *filter) {
		f.ForceBatch = true
	}
}

func WithFields(fields ...string) FilterOption {
	return func(f *filter) {
		f.Fields = stringsutil.Clean(fields)
	}
}

func WithOrder(field appmodel.OrderField, direction string) FilterOption {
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

func (f *filter) hasSingleSlug() bool {
	return len(f.Slugs) == 1
}

func (f *filter) hasSingleID() bool {
	return len(f.IDs) == 1
}

func (f *filter) hasAnyID() bool {
	return len(f.IDs) > 0 || len(f.ProjectIDs) > 0
}
