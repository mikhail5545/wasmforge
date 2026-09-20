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
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	statsmodel "github.com/mikhail5545/wasmforge/internal/models/proxy/stats"
	statsservice "github.com/mikhail5545/wasmforge/internal/services/proxy/stats"
)

type (
	OverviewRequest struct {
		From         *string          `query:"from,omitempty"`
		To           *string          `query:"to,omitempty"`
		Scope        statsmodel.Scope `query:"scope"`
		RouteID      *string          `query:"routeId,omitempty"`
		AppID        *string          `query:"appId,omitempty"`
		DeploymentID *string          `query:"deploymentId,omitempty"`
	}

	RoutesRequest struct {
		From  *string `query:"from,omitempty"`
		To    *string `query:"to,omitempty"`
		Limit *int    `query:"limit,omitempty"`
	}

	RouteSummaryRequest struct {
		RoutePath string  `query:"routePath"`
		From      *string `query:"from,omitempty"`
		To        *string `query:"to,omitempty"`
	}

	TimeseriesRequest struct {
		From          *string          `query:"from,omitempty"`
		To            *string          `query:"to,omitempty"`
		Scope         statsmodel.Scope `query:"scope"`
		RouteID       *string          `query:"routeId,omitempty"`
		AppID         *string          `query:"appId,omitempty"`
		DeploymentID  *string          `query:"deploymentId,omitempty"`
		BucketSeconds *int             `query:"bucketSeconds,omitempty"`
	}
)

func (r OverviewRequest) ToCommand() (statsservice.OverviewCommand, error) {
	from, to, err := parseFromTo(r.From, r.To)
	if err != nil {
		return statsservice.OverviewCommand{}, err
	}
	cmd := statsservice.OverviewCommand{
		From:  from,
		To:    to,
		Scope: r.Scope,
	}
	if r.RouteID != nil {
		routeID, err := uuid.Parse(*r.RouteID)
		if err != nil {
			return statsservice.OverviewCommand{}, echo.NewHTTPError(http.StatusBadRequest, "Invalid routeId format")
		}
		cmd.RouteID = &routeID
	}
	if r.AppID != nil {
		appID, err := uuid.Parse(*r.AppID)
		if err != nil {
			return statsservice.OverviewCommand{}, echo.NewHTTPError(http.StatusBadRequest, "Invalid appId format")
		}
		cmd.AppID = &appID
	}
	if r.DeploymentID != nil {
		deploymentID, err := uuid.Parse(*r.DeploymentID)
		if err != nil {
			return statsservice.OverviewCommand{}, echo.NewHTTPError(http.StatusBadRequest, "Invalid deploymentId format")
		}
		cmd.DeploymentID = &deploymentID
	}
	return cmd, nil
}

func (r RoutesRequest) ToCommand() (statsservice.RoutesCommand, error) {
	from, to, err := parseFromTo(r.From, r.To)
	if err != nil {
		return statsservice.RoutesCommand{}, err
	}
	return statsservice.RoutesCommand{
		From:  from,
		To:    to,
		Limit: r.Limit,
	}, nil
}

func (r RouteSummaryRequest) ToCommand() (statsservice.RouteSummaryCommand, error) {
	cmd := statsservice.RouteSummaryCommand{
		RoutePath: r.RoutePath,
	}
	if r.From != nil {
		fromTime, err := time.Parse(time.RFC3339, *r.From)
		if err != nil {
			return statsservice.RouteSummaryCommand{}, echo.NewHTTPError(http.StatusBadRequest, "Invalid from format")
		}
		cmd.From = &fromTime
	}
	if r.To != nil {
		toTime, err := time.Parse(time.RFC3339, *r.To)
		if err != nil {
			return statsservice.RouteSummaryCommand{}, echo.NewHTTPError(http.StatusBadRequest, "Invalid to format")
		}
		cmd.To = &toTime
	}
	return cmd, nil
}

func (r TimeseriesRequest) ToCommand() (statsservice.TimeseriesCommand, error) {
	from, to, err := parseFromTo(r.From, r.To)
	if err != nil {
		return statsservice.TimeseriesCommand{}, err
	}
	cmd := statsservice.TimeseriesCommand{
		From:          from,
		To:            to,
		Scope:         r.Scope,
		BucketSeconds: r.BucketSeconds,
	}
	if r.RouteID != nil {
		routeID, err := uuid.Parse(*r.RouteID)
		if err != nil {
			return statsservice.TimeseriesCommand{}, echo.NewHTTPError(http.StatusBadRequest, "Invalid routeId format")
		}
		cmd.RouteID = &routeID
	}
	if r.AppID != nil {
		appID, err := uuid.Parse(*r.AppID)
		if err != nil {
			return statsservice.TimeseriesCommand{}, echo.NewHTTPError(http.StatusBadRequest, "Invalid appId format")
		}
		cmd.AppID = &appID
	}
	if r.DeploymentID != nil {
		deploymentID, err := uuid.Parse(*r.DeploymentID)
		if err != nil {
			return statsservice.TimeseriesCommand{}, echo.NewHTTPError(http.StatusBadRequest, "Invalid deploymentId format")
		}
		cmd.DeploymentID = &deploymentID
	}
	return cmd, nil
}

func parseFromTo(fromStr, toStr *string) (*time.Time, *time.Time, error) {
	if fromStr == nil && toStr == nil {
		return nil, nil, nil
	}

	var fromTime, toTime *time.Time
	if fromStr != nil {
		parsedFrom, err := time.Parse(time.RFC3339, *fromStr)
		if err != nil {
			return nil, nil, echo.NewHTTPError(http.StatusBadRequest, "Invalid from format")
		}
		fromTime = &parsedFrom
	}
	if toStr != nil {
		parsedTo, err := time.Parse(time.RFC3339, *toStr)
		if err != nil {
			return nil, nil, echo.NewHTTPError(http.StatusBadRequest, "Invalid to format")
		}
		toTime = &parsedTo
	}
	return fromTime, toTime, nil
}
