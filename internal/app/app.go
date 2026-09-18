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

package app

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/mikhail5545/wasmforge/internal/admin"
	"github.com/mikhail5545/wasmforge/internal/database"
	routerepo "github.com/mikhail5545/wasmforge/internal/database/route"
	objectrepo "github.com/mikhail5545/wasmforge/internal/database/storage/object"
	routemodel "github.com/mikhail5545/wasmforge/internal/models/route"
	"github.com/mikhail5545/wasmforge/internal/proxy/server"
	"github.com/mikhail5545/wasmforge/internal/runtime/core"
	runtimewasm "github.com/mikhail5545/wasmforge/internal/runtime/wasm"
	statsservice "github.com/mikhail5545/wasmforge/internal/services/proxy/stats"
	"github.com/mikhail5545/wasmforge/internal/storage/artifacts"
	"github.com/mikhail5545/wasmforge/internal/storage/fs"
	"github.com/mikhail5545/wasmforge/internal/storage/materials"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type App struct {
	adminServer      *admin.Server
	proxyServer      *server.Server
	db               *gorm.DB
	logger           *zap.Logger
	repos            *Repositories
	services         *Services
	statsCollector   *statsservice.Collector
	runtime          core.Runtime
	artifactManager  artifacts.Manager
	materialProvider materials.Provider
	statsCancel      context.CancelFunc
	cleanup          func()
	cfg              *Config
}

func New(cfg *Config, runtimes ...core.Runtime) (*App, error) {
	logger, cleanup, err := newLogger(cfg.LogConfig)
	if err != nil {
		return nil, err
	}
	app := &App{
		logger:  logger,
		cleanup: cleanup,
		cfg:     cfg,
	}
	if len(runtimes) > 0 {
		app.runtime = runtimes[0]
	}
	return app, nil
}

func (a *App) Init(ctx context.Context) error {
	db, err := database.New()
	if err != nil {
		a.logger.Error("failed to connect to database", zap.Error(err))
		return err
	}
	a.db = db
	objectStore := fs.New(fs.Config{DataRoot: a.cfg.UploadsConfig.PluginsDirectory, MaxSizeBytes: 100 << 20}, a.logger)
	if a.runtime == nil {
		provider := artifacts.NewProvider(artifacts.ProviderParams{
			DataRoot: a.cfg.UploadsConfig.PluginsDirectory, ObjectRepo: objectrepo.New(a.db), ObjectStore: objectStore,
		}, a.logger)
		a.runtime, err = runtimewasm.New(ctx, provider, runtimewasm.Config{EnableLegacyEnv: true}, a.logger)
		if err != nil {
			return fmt.Errorf("initialize WASM runtime: %w", err)
		}
	}
	if compiler, ok := a.runtime.(artifacts.ModuleCompiler); ok {
		a.artifactManager = artifacts.NewManager(artifacts.Config{
			DataRoot: a.cfg.UploadsConfig.PluginsDirectory, MaxUploadSizeBytes: 100 << 20,
		}, artifacts.ManagerParams{ObjectRepo: objectrepo.New(a.db), ObjectStore: objectStore}, compiler, a.logger)
	}

	a.setupRepositories()
	materialEncryption, err := a.buildMaterialEncryption(ctx)
	if err != nil {
		return fmt.Errorf("initialize crypto material encryption: %w", err)
	}
	a.materialProvider = materials.NewProvider(materials.ProviderParams{
		DataRoot:          a.cfg.UploadsConfig.PluginsDirectory,
		EntryRepo:         a.repos.CryptoEntryRepo,
		MaterialRepo:      a.repos.CryptoMaterialRepo,
		EncryptionService: materialEncryption,
		RefBuilder:        materials.NewRefBuilder(a.cfg.UploadsConfig.PluginsDirectory),
		ObjectStore:       objectStore,
	}, a.logger)

	a.statsCollector = statsservice.NewCollector(a.repos.ProxyStatsRepo, statsservice.DefaultCollectorConfig(), a.logger)
	collectorCtx, collectorCancel := context.WithCancel(context.Background())
	a.statsCancel = collectorCancel
	a.statsCollector.Start(collectorCtx)

	proxyServer, err := server.New(ctx, a.runtime, a.statsCollector, a.logger)
	if err != nil {
		if a.statsCancel != nil {
			a.statsCancel()
		}
		_ = a.statsCollector.Shutdown(context.Background())
		a.logger.Error("failed to create proxy server", zap.Error(err))
		return err
	}
	a.proxyServer = proxyServer

	if err := a.setupServices(ctx); err != nil {
		a.logger.Error("failed to initialize auth services", zap.Error(err))
		return err
	}
	a.proxyServer.ConfigureDeployments(a.services.DeploymentSvc, 0)
	a.proxyServer.ConfigureAuth(a.repos.AuthConfigRepo, a.services.TokenValidator, a.services.TokenIssuer, a.repos.AuthAuditRepo)
	rebuilder := a.configureRebuilder()
	if err := a.restoreEnabledRoutes(ctx, rebuilder); err != nil {
		return fmt.Errorf("restore enabled routes: %w", err)
	}

	if err := a.services.ProxyConfigSvc.Init(ctx); err != nil {
		a.logger.Error("failed to initialize proxy config", zap.Error(err))
		return err
	}

	a.adminServer = admin.New(&admin.Dependencies{
		AppSvc:         a.services.AppSvc,
		DeploymentSvc:  a.services.DeploymentSvc,
		RouteMethodSvc: a.services.RouteMethodSvc,
		RouteSvc:       a.services.RouteSvc,
		ProxyServer:    a.proxyServer,
		ServerSvc:      a.services.ProxyServerSvc,
		ConfigSvc:      a.services.ProxyConfigSvc,
		ProxyStatsSvc:  a.services.ProxyStatsSvc,
	}, a.logger)
	return nil
}

func (a *App) restoreEnabledRoutes(ctx context.Context, rebuilder interface {
	AssembleRoute(context.Context, *routemodel.Route) error
}) error {
	enabled := true
	routes, err := a.repos.RouteRepo.UnpaginatedList(ctx,
		routerepo.WithEnabled(&enabled), routerepo.WithPreloads(routerepo.PreloadMethods),
	)
	if err != nil {
		return err
	}
	for _, route := range routes {
		if err := rebuilder.AssembleRoute(ctx, route); err != nil {
			return fmt.Errorf("assemble route %s: %w", route.Path, err)
		}
	}
	return nil
}

func (a *App) Start(ctx context.Context) error {
	errChan := make(chan error, 1)
	addr := ":" + strconv.FormatInt(a.cfg.AdminServerConfig.Port, 10)
	go a.adminServer.Start(ctx, addr, errChan)
	a.logger.Info("app started successfully")

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM, syscall.SIGINT)
	select {
	case sig := <-quit:
		a.logger.Info("received shutdown signal", zap.String("signal", sig.String()))
	case err := <-errChan:
		if err != nil {
			a.logger.Error("admin server stopped with error", zap.Error(err))
			return err
		}
		a.logger.Info("admin server stopped gracefully")
		return nil
	}
	return nil
}

func (a *App) Cleanup(ctx context.Context) error {
	a.logger.Info("cleaning up resources")
	var cleanupErr error
	if a.proxyServer != nil {
		if err := a.proxyServer.Shutdown(ctx); err != nil {
			a.logger.Error("failed to shutdown proxy server", zap.Error(err))
			cleanupErr = err
		}
	}
	if a.statsCancel != nil {
		a.statsCancel()
	}
	if a.statsCollector != nil {
		if err := a.statsCollector.Shutdown(ctx); err != nil {
			a.logger.Error("failed to shutdown proxy stats collector", zap.Error(err))
			if cleanupErr == nil {
				cleanupErr = err
			}
		}
	}
	if a.cleanup != nil {
		a.cleanup()
	}
	return cleanupErr
}
