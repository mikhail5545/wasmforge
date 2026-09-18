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

package server

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	auditrepo "github.com/mikhail5545/wasmforge/internal/database/auth/audit"
	configmodel "github.com/mikhail5545/wasmforge/internal/models/proxy/config"
	"github.com/mikhail5545/wasmforge/internal/proxy"
	"github.com/mikhail5545/wasmforge/internal/proxy/pipeline"
	"github.com/mikhail5545/wasmforge/internal/runtime/core"
	"github.com/mikhail5545/wasmforge/internal/security/token"
	"go.uber.org/zap"
)

type Server struct {
	rt              core.Runtime
	director        *proxy.Director
	pipelineFactory *proxy.PipelineFactory
	pipelineAuth    pipeline.Authenticator
	observer        proxy.RequestObserver
	logger          *zap.Logger
	httpSrv         *http.Server
	mu              sync.Mutex
	lastAddr        string
}

func (s *Server) HTTPServerInstance() *http.Server {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.httpSrv
}

func (s *Server) PipelineFactory() *proxy.PipelineFactory {
	return s.pipelineFactory
}

func (s *Server) PipelineAuthenticator() pipeline.Authenticator {
	return s.pipelineAuth
}

func (s *Server) ConfigureDeployments(plans proxy.RoutePlanBuilder, bodyLimit int64, logger *zap.Logger) {
	s.pipelineFactory = proxy.NewPipelineFactory(s.director, plans, bodyLimit, logger, s.observer)
}

func New(_ context.Context, runtime core.Runtime, observer proxy.RequestObserver, logger *zap.Logger) (*Server, error) {
	if logger == nil {
		logger = zap.NewNop()
	}
	director := proxy.NewDirector()
	return &Server{
		rt:       runtime,
		director: director,
		observer: observer,
		logger:   logger.With(zap.String("component", "proxy_server")),
	}, nil
}

func (s *Server) ConfigureAuth(
	configRepo pipeline.AuthConfigRepository,
	validator token.Validator,
	issuer token.Issuer,
	auditRepo auditrepo.Repository,
) {
	s.pipelineAuth = pipeline.NewAuthenticator(pipeline.AuthenticatorParams{
		ConfigRepo: configRepo,
		Validator:  validator,
		Issuer:     issuer,
		AuditRepo:  auditRepo,
	}, s.logger)
}

func (s *Server) Start(cfg *configmodel.Config, tlsCfg *tls.Config, ready chan<- error) {
	s.mu.Lock()
	if cfg == nil {
		s.mu.Unlock()
		ready <- fmt.Errorf("config cannot be nil")
		return
	}

	if s.httpSrv != nil {
		s.mu.Unlock()
		ready <- fmt.Errorf("server is already running")
		return
	}

	// Try to bind the address before starting the server to fail fast if the address is already in use or invalid
	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.ListenPort))
	if err != nil {
		s.mu.Unlock()
		ready <- fmt.Errorf("failed to bind address %s: %w", fmt.Sprintf(":%d", cfg.ListenPort), err)
		return
	}

	handler := http.Handler(s.director)
	if s.observer != nil {
		if overall := s.observer.OverallMiddleware(); overall != nil {
			handler = overall(handler)
		}
	}

	s.httpSrv = &http.Server{
		Handler:           handler,
		TLSConfig:         tlsCfg, // can be nil for non-TLS
		ReadHeaderTimeout: time.Duration(cfg.ReadHeaderTimeout) * time.Second,
	}
	s.mu.Unlock()

	ready <- nil // Notify about success

	s.logger.Info("address successfully claimed, starting proxy server")

	var serveFunc func() error

	if tlsCfg != nil {
		s.logger.Info("starting proxy server with TLS", zap.Int("port", cfg.ListenPort))
		serveFunc = func() error {
			return s.httpSrv.ServeTLS(lis, "", "")
		}
	} else {
		s.logger.Info("starting proxy server without TLS", zap.Int("port", cfg.ListenPort))
		serveFunc = func() error {
			return s.httpSrv.Serve(lis)
		}
	}

	// Serve will block until the server is stopped
	if err := serveFunc(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		s.logger.Error("proxy server stopped with error", zap.Error(err))

		// Reset state on failure to allow future restarts
		s.mu.Lock()
		s.httpSrv = nil
		s.mu.Unlock()
	}
}

// StopTraffic gracefully stops the server from accepting new requests while allowing in-flight requests to complete.
// After this, server can be restarted with Start() without needing to recreate the Server instance.
func (s *Server) StopTraffic(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.httpSrv == nil {
		return nil
	}

	s.logger.Info("stopping proxy server traffic")
	if err := s.httpSrv.Shutdown(ctx); err != nil {
		return err
	}
	s.httpSrv = nil
	return nil
}

// Shutdown completely shuts down the server, including stopping traffic and cleaning up resources.
func (s *Server) Shutdown(ctx context.Context) error {
	if err := s.StopTraffic(ctx); err != nil {
		return err
	}

	return s.StopImmediate(ctx)
}

func (s *Server) StopImmediate(ctx context.Context) error {
	s.logger.Info("cleaning up proxy server resources")

	if err := s.rt.Close(ctx); err != nil {
		s.logger.Error("failed to close runtime", zap.Error(err))
		return fmt.Errorf("failed to close runtime: %w", err)
	}
	return nil
}
