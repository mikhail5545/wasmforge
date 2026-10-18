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

package deployment

import (
	"strings"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/models/deployment"
	stringsutil "github.com/mikhail5545/wasmforge/internal/util/strings"
	uuidutil "github.com/mikhail5545/wasmforge/internal/util/uuid"
)

type filter struct {
	IDs           uuid.UUIDs
	AppIDs        uuid.UUIDs
	RouteIDs      uuid.UUIDs
	AppVersionIDs uuid.UUIDs
	ProjectIDs    uuid.UUIDs
	ProjectSlugs  []string

	ExecutionPhases []deployment.ExecutionPhase
	FailurePolicies []deployment.FailurePolicy

	ForceBatch bool

	Enabled *bool

	Preloads []Preload

	OrderField     deployment.OrderField
	OrderDirection string

	OrderBy string

	PageSize  int
	PageToken string
}

type FilterOption func(*filter)

func WithIDs(ids ...uuid.UUID) FilterOption {
	return func(f *filter) {
		f.IDs = uuidutil.OmitEmpty(ids)
	}
}

func WithAppIDs(appIDs ...uuid.UUID) FilterOption {
	return func(f *filter) {
		f.AppIDs = uuidutil.OmitEmpty(appIDs)
	}
}

func WithRouteIDs(routeIDs ...uuid.UUID) FilterOption {
	return func(f *filter) {
		f.RouteIDs = uuidutil.OmitEmpty(routeIDs)
	}
}

func WithProjectIDs(projectIDs ...uuid.UUID) FilterOption {
	return func(f *filter) {
		f.ProjectIDs = uuidutil.OmitEmpty(projectIDs)
	}
}

func WithProjectSlugs(projectSlugs ...string) FilterOption {
	return func(f *filter) {
		f.ProjectSlugs = stringsutil.OmitEmpty(projectSlugs)
	}
}

func WithAppVersionIDs(appVersionIDs ...uuid.UUID) FilterOption {
	return func(f *filter) {
		f.AppVersionIDs = uuidutil.OmitEmpty(appVersionIDs)
	}
}

func WithExecutionPhases(phases ...deployment.ExecutionPhase) FilterOption {
	return func(f *filter) {
		f.ExecutionPhases = stringsutil.OmitEmpty(phases)
	}
}

func WithPreloads(preloads ...Preload) FilterOption {
	return func(f *filter) {
		f.Preloads = stringsutil.OmitEmpty(preloads)
	}
}

func WithFailurePolicies(policies ...deployment.FailurePolicy) FilterOption {
	return func(f *filter) {
		f.FailurePolicies = stringsutil.OmitEmpty(policies)
	}
}

func WithForceBatch() FilterOption {
	return func(f *filter) {
		f.ForceBatch = true
	}
}

func WithEnabled(enabled bool) FilterOption {
	return func(f *filter) {
		f.Enabled = &enabled
	}
}

func WithOrder(field deployment.OrderField, direction string) FilterOption {
	return func(f *filter) {
		f.OrderField = field
		f.OrderDirection = strings.ToUpper(direction)
	}
}

// WithOrderBy allows specifying a custom order by clause for the query.
// It is available only for the [Repository.UnpaginatedList] method and should be used with caution,
// as it may lead to SQL injection if not handled properly.
func WithOrderBy(orderBy string) FilterOption {
	return func(f *filter) {
		f.OrderBy = orderBy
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

func (f *filter) hasAnyID() bool {
	return len(f.IDs) > 0 || len(f.AppIDs) > 0 || len(f.RouteIDs) > 0 || len(f.AppVersionIDs) > 0 || len(f.ProjectIDs) > 0
}

func (f *filter) hasSingleID() bool {
	return len(f.IDs) == 1
}
