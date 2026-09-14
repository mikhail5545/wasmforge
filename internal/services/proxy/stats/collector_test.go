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
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	statsrepo "github.com/mikhail5545/wasmforge/internal/database/proxy/stats"
	statsmodel "github.com/mikhail5545/wasmforge/internal/models/proxy/stats"
	"github.com/mikhail5545/wasmforge/internal/proxy"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func TestCollectorFlushesAggregatedRows(t *testing.T) {
	repo := &collectingRepo{}
	cfg := DefaultCollectorConfig()
	cfg.FlushInterval = 20 * time.Millisecond
	cfg.PruneInterval = time.Hour

	collector := NewCollector(repo, cfg, zap.NewNop())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	collector.Start(ctx)

	ts := time.Date(2026, 4, 20, 12, 0, 0, 0, time.UTC)
	for range 3 {
		collector.record(Event{
			Scope:      statsmodel.ScopeRoute,
			RoutePath:  "/api",
			StatusCode: 200,
			Duration:   10 * time.Millisecond,
			Timestamp:  ts,
		})
	}

	require.Eventually(t, func() bool {
		return len(repo.snapshot()) > 0
	}, time.Second, 20*time.Millisecond)

	require.NoError(t, collector.Shutdown(context.Background()))

	rows := repo.snapshot()
	require.Len(t, rows, 1)
	require.Equal(t, statsmodel.ScopeRoute, rows[0].Scope)
	require.Equal(t, "/api", rows[0].RoutePath)
	require.Equal(t, 200, rows[0].StatusCode)
	require.Equal(t, int64(3), rows[0].RequestCount)
}

func TestCollectorAttributesRequestAcrossResourceScopes(t *testing.T) {
	repo := &collectingRepo{}
	cfg := DefaultCollectorConfig()
	cfg.FlushInterval = 20 * time.Millisecond
	cfg.PruneInterval = time.Hour

	collector := NewCollector(repo, cfg, zap.NewNop())
	collector.Start(context.Background())
	defer collector.Shutdown(context.Background())

	routeID := uuid.New()
	appID := uuid.New()
	projectID := uuid.New()
	deploymentOneID := uuid.New()
	deploymentTwoID := uuid.New()
	middleware := collector.RequestMiddleware(proxy.RequestMetadata{
		RouteID: routeID, RoutePath: "/api",
		Deployments: []proxy.DeploymentMetadata{
			{DeploymentID: deploymentOneID, AppID: appID, ProjectID: projectID},
			{DeploymentID: deploymentTwoID, AppID: appID, ProjectID: projectID},
		},
	})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))

	recorder := httptest.NewRecorder()
	middleware.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "http://example.test/api", nil))

	require.Eventually(t, func() bool {
		return len(repo.snapshot()) >= 5
	}, time.Second, 20*time.Millisecond)

	rows := repo.snapshot()
	require.Len(t, rows, 5)
	byScope := make(map[statsmodel.Scope][]*statsmodel.RequestStat)
	for _, row := range rows {
		byScope[row.Scope] = append(byScope[row.Scope], row)
		require.Equal(t, "POST", row.Method)
		require.Equal(t, int64(1), row.RequestCount)
	}
	require.Len(t, byScope[statsmodel.ScopeRoute], 1)
	require.Len(t, byScope[statsmodel.ScopeApp], 1)
	require.Len(t, byScope[statsmodel.ScopeProject], 1)
	require.Len(t, byScope[statsmodel.ScopeDeployment], 2)
	require.Equal(t, routeID, byScope[statsmodel.ScopeRoute][0].RouteID)
	require.Equal(t, appID, byScope[statsmodel.ScopeApp][0].AppID)
	require.Equal(t, projectID, byScope[statsmodel.ScopeProject][0].ProjectID)
}

type collectingRepo struct {
	mu   sync.Mutex
	rows []*statsmodel.RequestStat
}

func (r *collectingRepo) DB() *gorm.DB {
	return nil
}

func (r *collectingRepo) WithTx(_ *gorm.DB) statsrepo.Repository {
	return r
}

func (r *collectingRepo) UpsertBatch(_ context.Context, rows []*statsmodel.RequestStat) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rows = append(r.rows, rows...)
	return nil
}

func (r *collectingRepo) ListWindow(_ context.Context, _ statsmodel.Scope, _ *string, _, _ time.Time) ([]*statsmodel.RequestStat, error) {
	return nil, nil
}

func (r *collectingRepo) PruneOlderThan(_ context.Context, _ time.Time) (int64, error) {
	return 0, nil
}

func (r *collectingRepo) snapshot() []*statsmodel.RequestStat {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]*statsmodel.RequestStat, len(r.rows))
	copy(out, r.rows)
	return out
}
