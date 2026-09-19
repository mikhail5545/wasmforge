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

package revision

import (
	"strings"

	"github.com/google/uuid"
	revisionmodel "github.com/mikhail5545/wasmforge/internal/models/deployment/revision"
	stringsutil "github.com/mikhail5545/wasmforge/internal/util/strings"
	uuidutil "github.com/mikhail5545/wasmforge/internal/util/uuid"
)

type filter struct {
	IDs           uuid.UUIDs
	DeploymentIDs uuid.UUIDs

	Numbers []uint64

	Actions []revisionmodel.Action

	OrderField     revisionmodel.OrderField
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

func WithDeploymentIDs(deploymentIDs ...uuid.UUID) FilterOption {
	return func(f *filter) {
		f.DeploymentIDs = uuidutil.OmitEmpty(deploymentIDs)
	}
}

func WithActions(actions ...revisionmodel.Action) FilterOption {
	return func(f *filter) {
		f.Actions = stringsutil.OmitEmpty(actions)
	}
}

func WithNumbers(numbers ...uint64) FilterOption {
	return func(f *filter) {
		f.Numbers = numbers
	}
}

func WithOrder(field revisionmodel.OrderField, direction string) FilterOption {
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

func newFilter(options ...FilterOption) *filter {
	f := &filter{}
	for _, opt := range options {
		opt(f)
	}
	return f
}

func (f *filter) hasSingleID() bool {
	return len(f.IDs) == 1
}

func (f *filter) hasUniqueIdentifier() bool {
	return len(f.IDs) == 1 || (len(f.DeploymentIDs) == 1 && len(f.Numbers) == 1)
}

func (f *filter) hasAnyID() bool {
	return len(f.IDs) > 0 || len(f.DeploymentIDs) > 0
}
