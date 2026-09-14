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

package stats

import (
	"time"

	"github.com/google/uuid"
)

type OverviewRequest struct {
	From         string     `query:"from" json:"-"`
	To           string     `query:"to" json:"-"`
	Scope        Scope      `query:"scope" json:"-"`
	RoutePath    *string    `query:"route" json:"-"`
	RouteID      *uuid.UUID `query:"route_id" json:"-"`
	AppID        *uuid.UUID `query:"app_id" json:"-"`
	ProjectID    *uuid.UUID `query:"project_id" json:"-"`
	DeploymentID *uuid.UUID `query:"deployment_id" json:"-"`
}

type RoutesRequest struct {
	From  string `query:"from" json:"-"`
	To    string `query:"to" json:"-"`
	Limit *int   `query:"limit" json:"-"`
}

type RouteSummaryRequest struct {
	Path string `query:"path" json:"-"`
	From string `query:"from" json:"-"`
	To   string `query:"to" json:"-"`
}

type TimeseriesRequest struct {
	From          string     `query:"from" json:"-"`
	To            string     `query:"to" json:"-"`
	Scope         Scope      `query:"scope" json:"-"`
	RoutePath     *string    `query:"route" json:"-"`
	RouteID       *uuid.UUID `query:"route_id" json:"-"`
	AppID         *uuid.UUID `query:"app_id" json:"-"`
	ProjectID     *uuid.UUID `query:"project_id" json:"-"`
	DeploymentID  *uuid.UUID `query:"deployment_id" json:"-"`
	BucketSeconds *int       `query:"bucket_seconds" json:"-"`
}

type OverviewResponse struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`

	Scope        Scope      `json:"scope"`
	RouteID      *uuid.UUID `json:"route_id,omitempty"`
	AppID        *uuid.UUID `json:"app_id,omitempty"`
	ProjectID    *uuid.UUID `json:"project_id,omitempty"`
	DeploymentID *uuid.UUID `json:"deployment_id,omitempty"`

	TotalRequests         int64              `json:"total_requests"`
	AverageRPS            float64            `json:"avg_rps"`
	AverageLatencyMs      float64            `json:"avg_latency_ms"`
	StatusCodeCounts      map[string]int64   `json:"status_code_counts"`
	StatusCodePercentages map[string]float64 `json:"status_code_percentages"`
	MethodCounts          map[string]int64   `json:"method_counts"`

	DroppedEvents uint64 `json:"dropped_events"`
}

type RouteSummary struct {
	RoutePath string `json:"route_path"`

	TotalRequests         int64              `json:"total_requests"`
	AverageRPS            float64            `json:"avg_rps"`
	AverageLatencyMs      float64            `json:"avg_latency_ms"`
	StatusCodeCounts      map[string]int64   `json:"status_code_counts"`
	StatusCodePercentages map[string]float64 `json:"status_code_percentages"`
	MethodCounts          map[string]int64   `json:"method_counts"`
}

type RouteSummaryResponse struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`

	Summary *RouteSummary `json:"summary"`
}

type RoutesResponse struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`

	Routes []*RouteSummary `json:"routes"`
}

type TimeseriesPoint struct {
	BucketStart time.Time `json:"bucket_start"`

	TotalRequests    int64            `json:"total_requests"`
	AverageLatencyMs float64          `json:"avg_latency_ms"`
	StatusCodeCounts map[string]int64 `json:"status_code_counts"`
	MethodCounts     map[string]int64 `json:"method_counts"`
}

type TimeseriesResponse struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`

	Scope         Scope      `json:"scope"`
	RoutePath     *string    `json:"route_path,omitempty"`
	RouteID       *uuid.UUID `json:"route_id,omitempty"`
	AppID         *uuid.UUID `json:"app_id,omitempty"`
	ProjectID     *uuid.UUID `json:"project_id,omitempty"`
	DeploymentID  *uuid.UUID `json:"deployment_id,omitempty"`
	BucketSeconds int        `json:"bucket_seconds"`

	Points []*TimeseriesPoint `json:"points"`
}
