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
	"strings"

	"github.com/google/uuid"
	objectmodel "github.com/mikhail5545/wasmforge/internal/models/storage/object"
	stringsutil "github.com/mikhail5545/wasmforge/internal/util/strings"
	uuidutil "github.com/mikhail5545/wasmforge/internal/util/uuid"
)

type filter struct {
	IDs          uuid.UUIDs
	ProjectIDs   uuid.UUIDs
	ProjectSlugs []string
	Keys         []string

	Statuses       []objectmodel.Status
	Search         string
	OrderField     objectmodel.OrderField
	OrderDirection string

	PageSize  int
	PageToken string
}

type FilterOption func(*filter)

func WithIDs(ids ...uuid.UUID) FilterOption {
	return func(filter *filter) {
		filter.IDs = uuidutil.OmitEmpty(ids)
	}
}

func WithProjectIDs(ids ...uuid.UUID) FilterOption {
	return func(filter *filter) {
		filter.ProjectIDs = uuidutil.OmitEmpty(ids)
	}
}

func WithProjectSlugs(slugs ...string) FilterOption {
	return func(filter *filter) {
		filter.ProjectSlugs = stringsutil.OmitEmpty(slugs)
	}
}

func WithKeys(keys ...string) FilterOption {
	return func(filter *filter) {
		filter.Keys = stringsutil.OmitEmpty(keys)
	}
}

func WithStatuses(statuses ...objectmodel.Status) FilterOption {
	return func(filter *filter) {
		filter.Statuses = stringsutil.OmitEmpty(statuses)
	}
}

func WithOrder(field objectmodel.OrderField, direction string) FilterOption {
	return func(filter *filter) {
		filter.OrderField = field
		filter.OrderDirection = strings.ToUpper(direction)
	}
}

func WithPagination(pageSize int, pageToken string) FilterOption {
	return func(filter *filter) {
		filter.PageSize = pageSize
		filter.PageToken = pageToken
	}
}

// WithSearch sets the search term for filtering artifact objects by name.
// Exclusive to list operations.
func WithSearch(search string) FilterOption {
	return func(filter *filter) {
		filter.Search = strings.TrimSpace(search)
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
	return len(f.IDs) == 1 || len(f.Keys) == 1
}

func (f *filter) hasAnyID() bool {
	return len(f.IDs) > 0 || len(f.Keys) > 0 || len(f.ProjectIDs) > 0
}
