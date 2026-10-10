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
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database/uow"
	statsmodel "github.com/mikhail5545/wasmforge/internal/models/proxy/stats"
	"github.com/mikhail5545/wasmforge/internal/proxy"
	"go.uber.org/zap"
)

type CollectorConfig struct {
	QueueSize       int
	FlushInterval   time.Duration
	Retention       time.Duration
	PruneInterval   time.Duration
	MaxBufferedKeys int
}

func DefaultCollectorConfig() CollectorConfig {
	return CollectorConfig{
		QueueSize:       8192,
		FlushInterval:   2 * time.Second,
		Retention:       7 * 24 * time.Hour,
		PruneInterval:   5 * time.Minute,
		MaxBufferedKeys: 50_000,
	}
}

type Event struct {
	Scope        statsmodel.Scope
	RoutePath    string
	RouteID      uuid.UUID
	AppID        uuid.UUID
	ProjectID    uuid.UUID
	DeploymentID uuid.UUID
	Method       string
	StatusCode   int
	Duration     time.Duration
	Timestamp    time.Time
}

type aggregateKey struct {
	Scope        statsmodel.Scope
	RoutePath    string
	RouteID      uuid.UUID
	AppID        uuid.UUID
	ProjectID    uuid.UUID
	DeploymentID uuid.UUID
	Method       string
	Bucket       time.Time
	StatusCode   int
}

type aggregateValue struct {
	RequestCount int64
	LatencySumNS int64
	LatencyMinNS int64
	LatencyMaxNS int64
}

type Collector struct {
	uow    uow.UnitOfWork
	logger *zap.Logger
	cfg    CollectorConfig

	events chan Event

	droppedEvents atomic.Uint64

	mu      sync.Mutex
	started atomic.Bool
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

func NewCollector(uow uow.UnitOfWork, cfg CollectorConfig, logger *zap.Logger) (*Collector, error) {
	if uow == nil {
		return nil, fmt.Errorf("unit of work is required")
	}
	if logger == nil {
		return nil, fmt.Errorf("logger is required")
	}

	defaults := DefaultCollectorConfig()
	if cfg.QueueSize <= 0 {
		cfg.QueueSize = defaults.QueueSize
	}
	if cfg.FlushInterval <= 0 {
		cfg.FlushInterval = defaults.FlushInterval
	}
	if cfg.Retention <= 0 {
		cfg.Retention = defaults.Retention
	}
	if cfg.PruneInterval <= 0 {
		cfg.PruneInterval = defaults.PruneInterval
	}
	if cfg.MaxBufferedKeys <= 0 {
		cfg.MaxBufferedKeys = defaults.MaxBufferedKeys
	}

	return &Collector{
		uow:    uow,
		logger: logger.Named("proxy-stats-collector"),
		cfg:    cfg,
		events: make(chan Event, cfg.QueueSize),
	}, nil
}

func (c *Collector) Start(ctx context.Context) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.started.Load() {
		return
	}
	runCtx, cancel := context.WithCancel(ctx)
	c.cancel = cancel
	c.started.Store(true)

	c.wg.Add(1)
	go c.run(runCtx)
}

func (c *Collector) Shutdown(ctx context.Context) error {
	c.mu.Lock()
	if !c.started.Load() {
		c.mu.Unlock()
		return nil
	}
	cancel := c.cancel
	c.mu.Unlock()

	if cancel != nil {
		cancel()
	}

	done := make(chan struct{})
	go func() {
		c.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *Collector) DroppedEvents() uint64 {
	return c.droppedEvents.Load()
}

func (c *Collector) RouteMiddleware(routePath string) func(http.Handler) http.Handler {
	return c.middleware(statsmodel.ScopeRoute, routePath)
}

func (c *Collector) OverallMiddleware() func(http.Handler) http.Handler {
	return c.middleware(statsmodel.ScopeOverall, "")
}

// RequestMiddleware records the request in each resource view. The same
// request is deliberately represented in multiple scopes; this makes every
// scope independently queryable and avoids reconstructing ownership from
// mutable deployment tables later.
func (c *Collector) RequestMiddleware(metadata proxy.RequestMetadata) func(http.Handler) http.Handler {
	metadata.Deployments = append([]proxy.DeploymentMetadata(nil), metadata.Deployments...)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now().UTC()
			recorder := newStatusCapturingResponseWriter(w)
			next.ServeHTTP(recorder, r)

			base := Event{
				RoutePath:  metadata.RoutePath,
				RouteID:    metadata.RouteID,
				Method:     r.Method,
				StatusCode: recorder.StatusCode(),
				Duration:   time.Since(start),
				Timestamp:  start,
			}
			c.recordRequest(base, metadata.Deployments)
		})
	}
}

func (c *Collector) recordRequest(base Event, deployments []proxy.DeploymentMetadata) {
	c.record(baseForScope(base, statsmodel.ScopeRoute))

	apps := make(map[uuid.UUID]struct{}, len(deployments))
	projects := make(map[uuid.UUID]struct{}, len(deployments))
	for _, deployment := range deployments {
		if deployment.AppID != uuid.Nil {
			apps[deployment.AppID] = struct{}{}
		}
		if deployment.ProjectID != uuid.Nil {
			projects[deployment.ProjectID] = struct{}{}
		}
	}
	for appID := range apps {
		event := baseForScope(base, statsmodel.ScopeApp)
		event.AppID = appID
		c.record(event)
	}
	for projectID := range projects {
		event := baseForScope(base, statsmodel.ScopeProject)
		event.ProjectID = projectID
		c.record(event)
	}
	for _, deployment := range deployments {
		if deployment.DeploymentID == uuid.Nil {
			continue
		}
		event := baseForScope(base, statsmodel.ScopeDeployment)
		event.DeploymentID = deployment.DeploymentID
		c.record(event)
	}
}

func baseForScope(event Event, scope statsmodel.Scope) Event {
	event.Scope = scope
	event.AppID = uuid.Nil
	event.ProjectID = uuid.Nil
	event.DeploymentID = uuid.Nil
	if scope != statsmodel.ScopeRoute {
		event.RouteID = uuid.Nil
		event.RoutePath = ""
	}
	return event
}

func (c *Collector) middleware(scope statsmodel.Scope, routePath string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now().UTC()
			recorder := newStatusCapturingResponseWriter(w)
			next.ServeHTTP(recorder, r)

			c.record(Event{
				Scope:      scope,
				RoutePath:  routePath,
				Method:     r.Method,
				StatusCode: recorder.StatusCode(),
				Duration:   time.Since(start),
				Timestamp:  start,
			})
		})
	}
}

func (c *Collector) record(event Event) {
	if !c.started.Load() {
		return
	}

	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now().UTC()
	}
	if event.Duration < 0 {
		event.Duration = 0
	}
	if event.StatusCode < 100 || event.StatusCode > 999 {
		event.StatusCode = http.StatusInternalServerError
	}

	select {
	case c.events <- event:
	default:
		dropped := c.droppedEvents.Add(1)
		if dropped%1000 == 1 {
			c.logger.Warn(
				"dropping proxy stats events due to full queue",
				zap.Uint64("dropped_total", dropped),
				zap.Int("queue_capacity", cap(c.events)),
			)
		}
	}
}

func (c *Collector) run(ctx context.Context) {
	defer func() {
		c.started.Store(false)
		c.wg.Done()
	}()

	aggregates := make(map[aggregateKey]*aggregateValue)
	flushTicker := time.NewTicker(c.cfg.FlushInterval)
	pruneTicker := time.NewTicker(c.cfg.PruneInterval)
	defer flushTicker.Stop()
	defer pruneTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			c.drainPending(aggregates)
			shutdownFlushCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			c.flushAggregates(shutdownFlushCtx, aggregates)
			cancel()
			return
		case event := <-c.events:
			c.aggregateEvent(aggregates, event)
		case <-flushTicker.C:
			c.flushAggregates(ctx, aggregates)
		case <-pruneTicker.C:
			c.pruneOldRows(ctx)
		}
	}
}

func (c *Collector) drainPending(aggregates map[aggregateKey]*aggregateValue) {
	for {
		select {
		case event := <-c.events:
			c.aggregateEvent(aggregates, event)
		default:
			return
		}
	}
}

func (c *Collector) aggregateEvent(aggregates map[aggregateKey]*aggregateValue, event Event) {
	key := aggregateKey{
		Scope:        event.Scope,
		RoutePath:    event.RoutePath,
		RouteID:      event.RouteID,
		AppID:        event.AppID,
		ProjectID:    event.ProjectID,
		DeploymentID: event.DeploymentID,
		Method:       normalizeMethod(event.Method),
		Bucket:       event.Timestamp.UTC().Truncate(time.Second),
		StatusCode:   event.StatusCode,
	}
	current, exists := aggregates[key]
	if !exists {
		if len(aggregates) >= c.cfg.MaxBufferedKeys {
			dropped := c.droppedEvents.Add(1)
			if dropped%1000 == 1 {
				c.logger.Warn(
					"dropping proxy stats events due to buffered aggregate limit",
					zap.Int("max_buffered_keys", c.cfg.MaxBufferedKeys),
					zap.Uint64("dropped_total", dropped),
				)
			}
			return
		}
		current = &aggregateValue{}
		aggregates[key] = current
	}

	latencyNS := event.Duration.Nanoseconds()
	current.RequestCount++
	current.LatencySumNS += latencyNS
	if current.RequestCount == 1 {
		current.LatencyMinNS = latencyNS
		current.LatencyMaxNS = latencyNS
		return
	}
	if latencyNS < current.LatencyMinNS {
		current.LatencyMinNS = latencyNS
	}
	if latencyNS > current.LatencyMaxNS {
		current.LatencyMaxNS = latencyNS
	}
}

func (c *Collector) flushAggregates(ctx context.Context, aggregates map[aggregateKey]*aggregateValue) {
	if len(aggregates) == 0 {
		return
	}

	rows := make([]*statsmodel.RequestStat, 0, len(aggregates))
	for key, value := range aggregates {
		rows = append(rows, &statsmodel.RequestStat{
			Scope:        key.Scope,
			RoutePath:    key.RoutePath,
			RouteID:      key.RouteID,
			AppID:        key.AppID,
			ProjectID:    key.ProjectID,
			DeploymentID: key.DeploymentID,
			BucketStart:  key.Bucket,
			StatusCode:   key.StatusCode,
			Method:       key.Method,
			RequestCount: value.RequestCount,
			LatencySumNS: value.LatencySumNS,
			LatencyMinNS: value.LatencyMinNS,
			LatencyMaxNS: value.LatencyMaxNS,
		})
	}

	if err := c.uow.Stats().UpsertBatch(ctx, rows); err != nil {
		c.logger.Error("failed to flush proxy stats aggregates", zap.Int("rows", len(rows)), zap.Error(err))
		return
	}

	for key := range aggregates {
		delete(aggregates, key)
	}
}

func normalizeMethod(method string) string {
	method = strings.ToUpper(strings.TrimSpace(method))
	switch method {
	case http.MethodConnect, http.MethodDelete, http.MethodGet, http.MethodHead,
		http.MethodOptions, http.MethodPatch, http.MethodPost, http.MethodPut,
		http.MethodTrace:
		return method
	case "":
		return "UNKNOWN"
	default:
		return "OTHER"
	}
}

func (c *Collector) pruneOldRows(ctx context.Context) {
	if c.cfg.Retention <= 0 {
		return
	}

	cutoff := time.Now().UTC().Add(-c.cfg.Retention)
	deleted, err := c.uow.Stats().PruneOlderThan(ctx, cutoff)
	if err != nil {
		c.logger.Error("failed to prune old proxy stats rows", zap.Time("cutoff", cutoff), zap.Error(err))
		return
	}
	if deleted > 0 {
		c.logger.Debug("pruned old proxy stats rows", zap.Int64("rows", deleted), zap.Time("cutoff", cutoff))
	}
}

type statusCapturingResponseWriter struct {
	http.ResponseWriter
	statusCode  int
	wroteHeader bool
}

func newStatusCapturingResponseWriter(w http.ResponseWriter) *statusCapturingResponseWriter {
	return &statusCapturingResponseWriter{
		ResponseWriter: w,
		statusCode:     http.StatusOK,
	}
}

func (w *statusCapturingResponseWriter) StatusCode() int {
	return w.statusCode
}

func (w *statusCapturingResponseWriter) WriteHeader(code int) {
	if !w.wroteHeader {
		w.statusCode = code
		w.wroteHeader = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusCapturingResponseWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusCapturingResponseWriter) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (w *statusCapturingResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, fmt.Errorf("response writer does not support hijacking")
	}
	return hijacker.Hijack()
}

func (w *statusCapturingResponseWriter) Push(target string, opts *http.PushOptions) error {
	pusher, ok := w.ResponseWriter.(http.Pusher)
	if !ok {
		return http.ErrNotSupported
	}
	return pusher.Push(target, opts)
}

func (w *statusCapturingResponseWriter) ReadFrom(reader io.Reader) (int64, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	if rf, ok := w.ResponseWriter.(io.ReaderFrom); ok {
		return rf.ReadFrom(reader)
	}
	return io.Copy(w.ResponseWriter, reader)
}
