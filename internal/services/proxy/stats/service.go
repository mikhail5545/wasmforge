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
	"context"
	"fmt"
	"sort"
	"strconv"
	"time"

	"github.com/google/uuid"
	statsrepo "github.com/mikhail5545/wasmforge/internal/database/proxy/stats"
	"github.com/mikhail5545/wasmforge/internal/database/uow"
	inerrors "github.com/mikhail5545/wasmforge/internal/errors"
	statsmodel "github.com/mikhail5545/wasmforge/internal/models/proxy/stats"
	"go.uber.org/zap"
)

const (
	defaultWindowDuration = 15 * time.Minute
	maxWindowDuration     = 7 * 24 * time.Hour
	defaultRouteLimit     = 20
	defaultBucketSeconds  = 60
)

type Service struct {
	uow       uow.UnitOfWork
	collector *Collector
	logger    *zap.Logger
}

func (s *Service) SetCollector(collector *Collector) {
	s.collector = collector
}

func New(uow uow.UnitOfWork, logger *zap.Logger) (*Service, error) {
	if uow == nil {
		return nil, fmt.Errorf("unit of work is required")
	}
	if logger == nil {
		return nil, fmt.Errorf("logger is required")
	}
	return &Service{
		uow:    uow,
		logger: logger.Named("proxy-stats-service"),
	}, nil
}

func (s *Service) Overview(ctx context.Context, cmd OverviewCommand) (*statsmodel.OverviewResponse, error) {
	if err := cmd.Validate(); err != nil {
		return nil, inerrors.NewValidationError("", err)
	}

	from, to, err := resolveWindow(cmd.From, cmd.To)
	if err != nil {
		return nil, err
	}

	id, err := resolveFilterIdentifier(cmd.Scope, cmd.RouteID, cmd.AppID, cmd.ProjectID, cmd.DeploymentID)
	if err != nil {
		return nil, err
	}

	rows, err := s.uow.Stats().List(ctx, from, to, id, statsrepo.WithScope(cmd.Scope))
	if err != nil {
		s.logger.Error("failed to list stats rows for overview", zap.Error(err))
		return nil, fmt.Errorf("failed to retrieve proxy stats overview: %w", err)
	}

	totalRequests, avgLatencyMs, statusCounts, methodCounts := summarizeRowsWithMethods(rows)
	resp := &statsmodel.OverviewResponse{
		From:                  from,
		To:                    to,
		Scope:                 cmd.Scope,
		RouteID:               cmd.RouteID,
		AppID:                 cmd.AppID,
		ProjectID:             cmd.ProjectID,
		DeploymentID:          cmd.DeploymentID,
		TotalRequests:         totalRequests,
		AverageRPS:            averageRPS(totalRequests, from, to),
		AverageLatencyMs:      avgLatencyMs,
		StatusCodeCounts:      statusCounts,
		StatusCodePercentages: buildStatusPercentages(statusCounts, totalRequests),
		MethodCounts:          methodCounts,
	}
	if s.collector != nil {
		resp.DroppedEvents = s.collector.DroppedEvents()
	}
	return resp, nil
}

func (s *Service) Routes(ctx context.Context, cmd RoutesCommand) (*statsmodel.RoutesResponse, error) {
	if err := cmd.Validate(); err != nil {
		return nil, inerrors.NewValidationError("", err)
	}

	from, to, err := resolveWindow(cmd.From, cmd.To)
	if err != nil {
		return nil, err
	}

	limit := defaultRouteLimit
	if cmd.Limit != nil {
		limit = *cmd.Limit
	}

	rows, err := s.uow.Stats().List(ctx, from, to, statsrepo.WithScope(statsmodel.ScopeRoute), statsrepo.WithLimit(limit))
	if err != nil {
		s.logger.Error("failed to list stats rows for route breakdown", zap.Error(err))
		return nil, fmt.Errorf("failed to retrieve route stats breakdown: %w", err)
	}

	grouped := make(map[string][]*statsmodel.RequestStat)
	for _, row := range rows {
		grouped[row.RoutePath] = append(grouped[row.RoutePath], row)
	}

	summaries := make([]*statsmodel.RouteSummary, 0, len(grouped))
	for routePath, routeRows := range grouped {
		totalRequests, avgLatencyMs, statusCounts, methodCounts := summarizeRowsWithMethods(routeRows)
		summaries = append(summaries, &statsmodel.RouteSummary{
			RoutePath:             routePath,
			TotalRequests:         totalRequests,
			AverageRPS:            averageRPS(totalRequests, from, to),
			AverageLatencyMs:      avgLatencyMs,
			StatusCodeCounts:      statusCounts,
			StatusCodePercentages: buildStatusPercentages(statusCounts, totalRequests),
			MethodCounts:          methodCounts,
		})
	}

	sort.Slice(summaries, func(i, j int) bool {
		if summaries[i].TotalRequests == summaries[j].TotalRequests {
			return summaries[i].RoutePath < summaries[j].RoutePath
		}
		return summaries[i].TotalRequests > summaries[j].TotalRequests
	})

	return &statsmodel.RoutesResponse{
		From:   from,
		To:     to,
		Routes: summaries,
	}, nil
}

func (s *Service) RouteSummary(ctx context.Context, cmd RouteSummaryCommand) (*statsmodel.RouteSummary, error) {
	if err := cmd.Validate(); err != nil {
		return nil, inerrors.NewValidationError("", err)
	}

	from, to, err := resolveWindow(cmd.From, cmd.To)
	if err != nil {
		return nil, err
	}

	rows, err := s.uow.Stats().List(ctx, from, to, statsrepo.WithScope(statsmodel.ScopeRoute), statsrepo.WithRoutePath(cmd.RoutePath))
	if err != nil {
		s.logger.Error("failed to list stats rows for route breakdown", zap.Error(err))
		return nil, fmt.Errorf("failed to retrieve route stats breakdown: %w", err)
	}

	totalRequests, avgLatencyMs, statusCounts, methodCounts := summarizeRowsWithMethods(rows)
	summary := &statsmodel.RouteSummary{
		RoutePath:             cmd.RoutePath,
		TotalRequests:         totalRequests,
		AverageRPS:            averageRPS(totalRequests, from, to),
		AverageLatencyMs:      avgLatencyMs,
		StatusCodeCounts:      statusCounts,
		StatusCodePercentages: buildStatusPercentages(statusCounts, totalRequests),
		MethodCounts:          methodCounts,
	}

	return summary, nil
}

func (s *Service) Timeseries(ctx context.Context, cmd TimeseriesCommand) (*statsmodel.TimeseriesResponse, error) {
	if err := cmd.Validate(); err != nil {
		return nil, inerrors.NewValidationError("", err)
	}

	from, to, err := resolveWindow(cmd.From, cmd.To)
	if err != nil {
		return nil, err
	}

	bucketSeconds := defaultBucketSeconds
	if cmd.BucketSeconds != nil {
		bucketSeconds = *cmd.BucketSeconds
	}

	id, err := resolveFilterIdentifier(cmd.Scope, cmd.RouteID, cmd.AppID, cmd.ProjectID, cmd.DeploymentID)
	if err != nil {
		return nil, err
	}

	rows, err := s.uow.Stats().List(ctx, from, to, id, statsrepo.WithScope(cmd.Scope))
	if err != nil {
		s.logger.Error("failed to list stats rows for timeseries", zap.Error(err))
		return nil, fmt.Errorf("failed to retrieve stats timeseries: %w", err)
	}

	bucketDuration := time.Duration(bucketSeconds) * time.Second
	grouped := make(map[time.Time][]*statsmodel.RequestStat)
	for _, row := range rows {
		bucketStart := row.BucketStart.UTC().Truncate(bucketDuration)
		grouped[bucketStart] = append(grouped[bucketStart], row)
	}

	keys := make([]time.Time, 0, len(grouped))
	for key := range grouped {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		return keys[i].Before(keys[j])
	})

	points := make([]*statsmodel.TimeseriesPoint, 0, len(keys))
	for _, key := range keys {
		totalRequests, avgLatencyMs, statusCounts, methodCounts := summarizeRowsWithMethods(grouped[key])
		points = append(points, &statsmodel.TimeseriesPoint{
			BucketStart:      key,
			TotalRequests:    totalRequests,
			AverageLatencyMs: avgLatencyMs,
			StatusCodeCounts: statusCounts,
			MethodCounts:     methodCounts,
		})
	}

	return &statsmodel.TimeseriesResponse{
		From:          from,
		To:            to,
		Scope:         cmd.Scope,
		RouteID:       cmd.RouteID,
		AppID:         cmd.AppID,
		ProjectID:     cmd.ProjectID,
		DeploymentID:  cmd.DeploymentID,
		BucketSeconds: bucketSeconds,
		Points:        points,
	}, nil
}

func resolveWindow(from, to *time.Time) (time.Time, time.Time, error) {
	now := time.Now().UTC()

	var (
		resolvedFrom time.Time
		resolvedTo   time.Time
	)

	if to == nil || to.IsZero() {
		resolvedTo = now
	} else {
		resolvedTo = to.UTC()
	}

	if from == nil || from.IsZero() {
		resolvedFrom = resolvedTo.Add(-defaultWindowDuration)
	} else {
		resolvedFrom = from.UTC()
	}

	if !resolvedTo.After(resolvedFrom) {
		return time.Time{}, time.Time{}, inerrors.NewValidationError("To must be greater than from.")
	}
	if resolvedTo.Sub(resolvedFrom) > maxWindowDuration {
		return time.Time{}, time.Time{}, inerrors.NewValidationError("Time window exceeds maximum supported range of %s.", maxWindowDuration)
	}

	return resolvedFrom, resolvedTo, nil
}

func resolveFilterIdentifier(scope statsmodel.Scope, routeID, appID, projectID, deploymentID *uuid.UUID) (statsrepo.FilterOption, error) {
	switch scope {
	case statsmodel.ScopeRoute:
		if routeID == nil {
			return nil, inerrors.NewValidationError("RouteID is required for ScopeRoute.")
		}
		return statsrepo.WithRouteID(*routeID), nil
	case statsmodel.ScopeApp:
		if appID == nil {
			return nil, inerrors.NewValidationError("AppID is required for ScopeApp.")
		}
		return statsrepo.WithAppID(*appID), nil
	case statsmodel.ScopeProject:
		if projectID == nil {
			return nil, inerrors.NewValidationError("ProjectID is required for ScopeProject.")
		}
		return statsrepo.WithProjectID(*projectID), nil
	case statsmodel.ScopeDeployment:
		if deploymentID == nil {
			return nil, inerrors.NewValidationError("DeploymentID is required for ScopeDeployment.")
		}
		return statsrepo.WithDeploymentID(*deploymentID), nil
	case statsmodel.ScopeOverall:
		return nil, nil
	default:
		return nil, inerrors.NewValidationError("Invalid scope: %s", scope)
	}
}

func summarizeRowsWithMethods(rows []*statsmodel.RequestStat) (int64, float64, map[string]int64, map[string]int64) {
	statusCounts := make(map[string]int64)
	methodCounts := make(map[string]int64)
	var totalRequests int64
	var latencySum int64

	for _, row := range rows {
		totalRequests += row.RequestCount
		latencySum += row.LatencySumNS
		statusCounts[strconv.Itoa(row.StatusCode)] += row.RequestCount
		method := row.Method
		if method == "" {
			method = "UNKNOWN"
		}
		methodCounts[method] += row.RequestCount
	}

	var avgLatencyMs float64
	if totalRequests > 0 {
		avgLatencyMs = float64(latencySum) / float64(totalRequests) / float64(time.Millisecond)
	}

	return totalRequests, avgLatencyMs, statusCounts, methodCounts
}

func buildStatusPercentages(statusCounts map[string]int64, totalRequests int64) map[string]float64 {
	percentages := make(map[string]float64, len(statusCounts))
	if totalRequests == 0 {
		return percentages
	}

	for code, count := range statusCounts {
		percentages[code] = (float64(count) / float64(totalRequests)) * 100
	}
	return percentages
}

func averageRPS(totalRequests int64, from, to time.Time) float64 {
	windowSeconds := to.Sub(from).Seconds()
	if windowSeconds <= 0 {
		return 0
	}
	return float64(totalRequests) / windowSeconds
}
