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

package project

import (
	"strings"

	"github.com/google/uuid"
	projectmodel "github.com/mikhail5545/wasmforge/internal/models/project"
	stringsutil "github.com/mikhail5545/wasmforge/internal/util/strings"
	uuidutil "github.com/mikhail5545/wasmforge/internal/util/uuid"
)

type filter struct {
	IDs            uuid.UUIDs
	Slugs          []string
	Statuses       []projectmodel.Status
	Search         string
	OrderField     projectmodel.OrderField
	OrderDirection string
	PageSize       int
	PageToken      string
}

type FilterOption func(*filter)

func WithIDs(ids ...uuid.UUID) FilterOption {
	return func(f *filter) {
		f.IDs = uuidutil.OmitEmpty(ids)
	}
}

func WithSlugs(slugs ...string) FilterOption {
	return func(f *filter) {
		f.Slugs = stringsutil.OmitEmpty(slugs)
	}
}

func WithStatuses(statuses ...projectmodel.Status) FilterOption {
	return func(f *filter) {
		f.Statuses = stringsutil.OmitEmpty(statuses)
	}
}

func WithOrder(field projectmodel.OrderField, direction string) FilterOption {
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

// WithSearch sets the search term for filtering projects by name or slug.
// Exclusive to list operations.
func WithSearch(search string) FilterOption {
	return func(f *filter) {
		f.Search = strings.TrimSpace(search)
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

func (f *filter) hasSingleSlug() bool {
	return len(f.Slugs) == 1
}

func (f *filter) hasAnyID() bool {
	return len(f.IDs) > 0
}
