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

package revision

import (
	"github.com/google/uuid"
	revisionmodel "github.com/mikhail5545/wasmforge/internal/models/deployment/revision"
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
		f.Actions = actions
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
		f.OrderDirection = direction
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
