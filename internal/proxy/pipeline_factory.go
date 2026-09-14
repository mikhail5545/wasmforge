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

package proxy

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	routemodel "github.com/mikhail5545/wasmforge/internal/models/route"
	methodmodel "github.com/mikhail5545/wasmforge/internal/models/route/method"
	"github.com/mikhail5545/wasmforge/internal/proxy/pipeline"
	"go.uber.org/zap"
)

type RoutePlanBuilder interface {
	CompileRoutePlan(context.Context, uuid.UUID, http.Handler, pipeline.Authenticator, int64) (*pipeline.Pipeline, error)
}

type RouteRegistry interface {
	Register(path string, handler http.Handler) error
	Remove(path string) error
}

// PipelineFactory installs stable route handlers and atomically replaces their
// complete execution plans on deployment or route changes.
type PipelineFactory struct {
	registry  RouteRegistry
	plans     RoutePlanBuilder
	bodyLimit int64
	mu        sync.Mutex
	installed map[string]*pipeline.AtomicHandler
	logger    *zap.Logger
	observer  RequestObserver
}

func NewPipelineFactory(registry RouteRegistry, plans RoutePlanBuilder, bodyLimit int64, logger *zap.Logger, observers ...RequestObserver) *PipelineFactory {
	if logger == nil {
		logger = zap.NewNop()
	}
	var observer RequestObserver
	if len(observers) > 0 {
		observer = observers[0]
	}
	return &PipelineFactory{
		registry:  registry,
		plans:     plans,
		bodyLimit: bodyLimit,
		installed: make(map[string]*pipeline.AtomicHandler),
		logger:    logger.Named("pipeline-factory"),
		observer:  observer,
	}
}

func (f *PipelineFactory) Assemble(ctx context.Context, route *routemodel.Route, authenticator pipeline.Authenticator) error {
	if route == nil {
		return errors.New("route is required")
	}
	if f.registry == nil || f.plans == nil {
		return errors.New("pipeline factory dependencies are incomplete")
	}

	upstream, err := pipelineUpstream(route)
	if err != nil {
		return err
	}

	plan, err := f.plans.CompileRoutePlan(ctx, route.ID, upstream, authenticator, f.bodyLimit)
	if err != nil {
		return fmt.Errorf("build route plan: %w", err)
	}

	handler, err := f.buildRouteHandler(route, plan)
	if err != nil {
		return err
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	if existing := f.installed[route.Path]; existing != nil {
		existing.Swap(handler)
		return nil
	}

	atomicHandler := pipeline.NewAtomicHandler(handler)

	if err := f.registry.Register(route.Path, atomicHandler); err != nil {
		return err
	}
	f.installed[route.Path] = atomicHandler

	return nil
}

func (f *PipelineFactory) Disassemble(path string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.installed[path]; !ok {
		return fmt.Errorf("pipeline route not found: %s", path)
	}
	if err := f.registry.Remove(path); err != nil {
		return err
	}
	delete(f.installed, path)
	return nil
}

// Owns reports whether path is currently backed by an atomic deployment
// pipeline. It is used by the migration-aware factory when removing routes.
func (f *PipelineFactory) Owns(path string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.installed[path]
	return ok
}

func pipelineUpstream(route *routemodel.Route) (http.Handler, error) {
	if strings.TrimSpace(route.TargetURL) == "" {
		return nil, nil
	}

	target, err := url.Parse(route.TargetURL)
	if err != nil {
		return nil, fmt.Errorf("invalid target URL: %w", err)
	}

	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.Transport = newTransportFromRoute(route)
	proxy.Director = nil
	proxy.Rewrite = func(req *httputil.ProxyRequest) {
		req.Out.URL.Scheme = target.Scheme
		req.Out.URL.Host = target.Host
		suffix := strings.TrimPrefix(req.In.URL.Path, route.Path)
		switch {
		case target.Path == "":
			req.Out.URL.Path = suffix
		case suffix == "":
			req.Out.URL.Path = strings.TrimRight(target.Path, "/") + "/"
		default:
			req.Out.URL.Path = strings.TrimRight(target.Path, "/") + "/" + strings.TrimLeft(suffix, "/")
		}
		if target.RawQuery == "" || req.In.URL.RawQuery == "" {
			req.Out.URL.RawQuery = target.RawQuery + req.In.URL.RawQuery
		} else {
			req.Out.URL.RawQuery = target.RawQuery + "&" + req.In.URL.RawQuery
		}
	}
	return proxy, nil
}

func (f *PipelineFactory) buildRouteHandler(route *routemodel.Route, plan *pipeline.Pipeline, outer ...func(http.Handler) http.Handler) (http.Handler, error) {
	handler := pipeline.NewHTTPHandler(plan, f.bodyLimit, route.ID)

	middlewares := append([]func(http.Handler) http.Handler{}, outer...)
	middlewares = prependMethodConfigMiddleware(route.Methods, middlewares)
	middlewares = append([]func(http.Handler) http.Handler{
		NewRejectMethodMiddleware(extractAllowedMethods(route.Methods)...),
	}, middlewares...)
	if f.observer != nil {
		middleware := f.routeObserver(route, plan)
		if middleware != nil {
			middlewares = append([]func(http.Handler) http.Handler{middleware}, middlewares...)
		}
	}

	for _, middleware := range slices.Backward(middlewares) {
		handler = middleware(handler)
	}

	return handler, nil
}

func (f *PipelineFactory) routeObserver(route *routemodel.Route, plan *pipeline.Pipeline) func(http.Handler) http.Handler {
	if dimensioned, ok := f.observer.(DimensionedRequestObserver); ok {
		metadata := RequestMetadata{RouteID: route.ID, RoutePath: route.Path}
		if plan != nil {
			metadata.Deployments = make([]DeploymentMetadata, 0, len(plan.Deployments))
			for _, deployment := range plan.Deployments {
				metadata.Deployments = append(metadata.Deployments, DeploymentMetadata{
					DeploymentID: deployment.DeploymentID,
					AppID:        deployment.AppID,
					ProjectID:    deployment.ProjectID,
				})
			}
		}
		return dimensioned.RequestMiddleware(metadata)
	}
	return f.observer.RouteMiddleware(route.Path)
}

func newTransportFromRoute(route *routemodel.Route) *http.Transport {
	if route == nil {
		return nil
	}

	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		IdleConnTimeout:       time.Duration(route.IdleConnTimeout) * time.Second,
		TLSHandshakeTimeout:   time.Duration(route.TLSHandshakeTimeout) * time.Second,
		ExpectContinueTimeout: time.Duration(route.ExpectContinueTimeout) * time.Second,
	}
	if route.ResponseHeaderTimeout != nil {
		transport.ResponseHeaderTimeout = time.Duration(*route.ResponseHeaderTimeout) * time.Second
	}
	if route.MaxIdleCons != nil {
		transport.MaxIdleConns = *route.MaxIdleCons
	}
	if route.MaxIdleConsPerHost != nil {
		transport.MaxIdleConnsPerHost = *route.MaxIdleConsPerHost
	}
	if route.MaxConsPerHost != nil {
		transport.MaxConnsPerHost = *route.MaxConsPerHost
	}
	return transport
}

// extractAllowedMethods converts RouteMethod objects to a slice of method strings
func extractAllowedMethods(methods []*methodmodel.RouteMethod) []string {
	if len(methods) == 0 {
		return nil
	}

	allowed := make([]string, 0, len(methods))
	for _, m := range methods {
		if m == nil {
			continue
		}
		allowed = append(allowed, m.Method)
	}
	return allowed
}

func prependMethodConfigMiddleware(methods []*methodmodel.RouteMethod, middlewares []func(http.Handler) http.Handler) []func(http.Handler) http.Handler {
	methodConfigMap := make(map[string]*methodmodel.RouteMethod, len(methods))
	for _, m := range methods {
		if m == nil {
			continue
		}
		methodConfigMap[m.Method] = m
	}
	methodConfigMw := NewMethodConfigMiddleware(methodConfigMap)
	return append([]func(http.Handler) http.Handler{methodConfigMw}, middlewares...)
}
