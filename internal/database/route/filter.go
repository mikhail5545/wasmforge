/*
 * Copyright (c) 2026. Mikhail Kulik.
 *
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

package route

import (
	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/models/route"
	stringsutil "github.com/mikhail5545/wasmforge/internal/util/strings"
	uuidutil "github.com/mikhail5545/wasmforge/internal/util/uuid"
)

type filter struct {
	IDs        uuid.UUIDs
	Paths      []string
	TargetURLs []string

	Enabled *bool

	ForceBatch bool

	Preloads []Preload

	OrderField     route.OrderField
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

func WithPaths(paths ...string) FilterOption {
	return func(f *filter) {
		f.Paths = stringsutil.Clean(paths)
	}
}

func WithTargetURLs(targetURLs ...string) FilterOption {
	return func(f *filter) {
		f.TargetURLs = stringsutil.Clean(targetURLs)
	}
}

func WithEnabled(enabled *bool) FilterOption {
	return func(f *filter) {
		f.Enabled = enabled
	}
}

func WithForceBatch() FilterOption {
	return func(f *filter) {
		f.ForceBatch = true
	}
}

func WithPreloads(preloads ...Preload) FilterOption {
	return func(f *filter) {
		f.Preloads = preloads
	}
}

func WithOrder(field route.OrderField, direction string) FilterOption {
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

func (f *filter) hasSinglePath() bool {
	return len(f.Paths) == 1
}

func (f *filter) hasAnyID() bool {
	return len(f.IDs) > 0
}
