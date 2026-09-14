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

package stats

import (
	"github.com/google/uuid"
	statsmodel "github.com/mikhail5545/wasmforge/internal/models/proxy/stats"
)

type filter struct {
	RoutePath    *string
	RouteID      *uuid.UUID
	AppID        *uuid.UUID
	DeploymentID *uuid.UUID
	ProjectID    *uuid.UUID

	Scope statsmodel.Scope

	Limit *int
}

type FilterOption func(*filter)

func WithScope(scope statsmodel.Scope) FilterOption {
	return func(f *filter) {
		f.Scope = scope
	}
}

func WithRoutePath(path string) FilterOption {
	return func(f *filter) {
		f.RoutePath = &path
	}
}

func WithRouteID(id uuid.UUID) FilterOption {
	return func(f *filter) {
		f.RouteID = &id
	}
}

func WithAppID(id uuid.UUID) FilterOption {
	return func(f *filter) {
		f.AppID = &id
	}
}

func WithDeploymentID(id uuid.UUID) FilterOption {
	return func(f *filter) {
		f.DeploymentID = &id
	}
}

func WithProjectID(id uuid.UUID) FilterOption {
	return func(f *filter) {
		f.ProjectID = &id
	}
}

func WithLimit(limit int) FilterOption {
	return func(f *filter) {
		f.Limit = &limit
	}
}

func newFilter(options ...FilterOption) *filter {
	f := &filter{}
	for _, opt := range options {
		opt(f)
	}
	return f
}
