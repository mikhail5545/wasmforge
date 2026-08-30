package proxy

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/models/route"
	"github.com/mikhail5545/wasmforge/internal/proxy/pipeline"
	"go.uber.org/zap"
)

type RoutePlanBuilder interface {
	CompileRoutePlan(context.Context, uuid.UUID, http.Handler, pipeline.Authenticator, int64) (*pipeline.Pipeline, error)
}

// PipelineFactory installs stable route handlers and atomically replaces their
// complete execution plans on deployment or route changes.
type PipelineFactory struct {
	builder   Builder
	plans     RoutePlanBuilder
	bodyLimit int64
	mu        sync.Mutex
	installed map[string]*pipeline.AtomicHTTPHandler
	logger    *zap.Logger
}

func NewPipelineFactory(builder Builder, plans RoutePlanBuilder, bodyLimit int64, logger *zap.Logger) *PipelineFactory {
	return &PipelineFactory{
		builder:   builder,
		plans:     plans,
		bodyLimit: bodyLimit,
		installed: make(map[string]*pipeline.AtomicHTTPHandler),
		logger:    logger.Named("pipeline-factory"),
	}
}

func (f *PipelineFactory) Assemble(ctx context.Context, model *route.Route, authenticator pipeline.Authenticator, outer ...func(http.Handler) http.Handler) error {
	if model == nil {
		return errors.New("route is required")
	}
	if f.builder == nil || f.plans == nil {
		f.logger.Error("pipeline factory dependencies are incomplete", zap.Bool("builder_nil", f.builder == nil), zap.Bool("plans_nil", f.plans == nil))
		return errors.New("pipeline factory dependencies are incomplete")
	}

	upstream, err := pipelineUpstream(model)
	if err != nil {
		return err
	}

	plan, err := f.plans.CompileRoutePlan(ctx, model.ID, upstream, authenticator, f.bodyLimit)
	if err != nil {
		return fmt.Errorf("build route plan: %w", err)
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	if installed := f.installed[model.Path]; installed != nil {
		return installed.Swap(plan, f.bodyLimit)
	}

	handler, err := pipeline.NewAtomicHTTPHandler(plan, f.bodyLimit)
	if err != nil {
		f.logger.Error("failed to create atomic HTTP handler", zap.Error(err))
		return err
	}

	outer = prependMethodConfigMiddleware(model.Methods, outer)
	outer = append([]func(http.Handler) http.Handler{createRouteIDMiddleware(model.ID)}, outer...)

	if err := f.builder.BuildAppRoute(model.Path, extractAllowedMethods(model.Methods), handler, outer...); err != nil {
		f.logger.Error("failed to build app route", zap.String("path", model.Path), zap.Error(err))
		return fmt.Errorf("register pipeline route: %w", err)
	}
	f.installed[model.Path] = handler
	return nil
}

func (f *PipelineFactory) Disassemble(path string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.installed[path]; !ok {
		return fmt.Errorf("pipeline route not found: %s", path)
	}
	if err := f.builder.RemoveRoute(path); err != nil {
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

func pipelineUpstream(model *route.Route) (http.Handler, error) {
	if strings.TrimSpace(model.TargetURL) == "" {
		return nil, nil
	}

	target, err := url.Parse(model.TargetURL)
	if err != nil {
		return nil, fmt.Errorf("invalid target URL: %w", err)
	}

	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.Transport = newTransport(TransportConfig{
		Conn: ConsConfig{
			MaxIdleCons:        model.MaxIdleCons,
			MaxIdleConsPerHost: model.MaxIdleConsPerHost,
			MaxConsPerHost:     model.MaxConsPerHost,
		},
		Timeout: TimeoutConfig{
			IdleConnTimeout:       model.IdleConnTimeout,
			TLSHandshakeTimeout:   model.TLSHandshakeTimeout,
			ExpectContinueTimeout: model.ExpectContinueTimeout,
			ResponseHeaderTimeout: model.ResponseHeaderTimeout,
		},
	})
	proxy.Rewrite = func(req *httputil.ProxyRequest) {
		path := strings.TrimPrefix(req.In.URL.Path, model.Path)
		req.Out.URL.Path = path
	}
	return proxy, nil
}
