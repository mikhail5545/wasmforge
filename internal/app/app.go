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
	routerepo "github.com/mikhail5545/wasmforge/internal/database/route"
	"github.com/mikhail5545/wasmforge/internal/proxy"
	"github.com/mikhail5545/wasmforge/internal/proxy/server"
	"github.com/mikhail5545/wasmforge/internal/runtime/core"
	"github.com/mikhail5545/wasmforge/internal/runtime/wasm"
	"github.com/mikhail5545/wasmforge/internal/security/encryption"
	statsservice "github.com/mikhail5545/wasmforge/internal/services/proxy/stats"
	"go.uber.org/zap"
)

type App struct {
	adminServer    *admin.Server
	proxyServer    *server.Server
	logger         *zap.Logger
	rebuilder      proxy.Rebuilder
	statsCollector *statsservice.Collector
	runtime        core.Runtime
	encryption     encryption.Service

	storage  storageComponents
	services serviceComponents
	database databaseComponents
	tokens   tokenComponents

	statsCancel context.CancelFunc
	cleanup     func()
	cfg         Config
}

func New(cfg Config) (*App, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	logger, cleanup, err := newLogger(cfg.LogConfig)
	if err != nil {
		return nil, err
	}
	app := &App{
		logger:  logger,
		cleanup: cleanup,
		cfg:     cfg,
	}
	return app, nil
}

func (a *App) Init(ctx context.Context) error {
	return a.cleanupWrapper(ctx, func(ctx context.Context) error {
		db, err := a.setupDatabase()
		if err != nil {
			return fmt.Errorf("failed to set up database: %w", err)
		}
		a.database = db

		encryptionService, err := a.setupEncryption(ctx, a.cfg)
		if err != nil {
			a.logger.Error("failed to setup encryption", zap.Error(err))
			return fmt.Errorf("failed to setup encryption: %w", err)
		}
		a.encryption = encryptionService

		objectStore, err := a.setupObjectStore(ctx, a.cfg)
		if err != nil {
			a.logger.Error("failed to setup object store", zap.Error(err))
			return fmt.Errorf("failed to setup object store: %w", err)
		}
		a.storage.objectStore = objectStore
		artifactsProvider, artifactsManager, err := a.setupArtifacts(a.cfg)
		if err != nil {
			a.logger.Error("failed to setup artifacts", zap.Error(err))
			return fmt.Errorf("failed to setup artifacts: %w", err)
		}
		a.storage.artifactProvider = artifactsProvider
		a.storage.artifactManager = artifactsManager

		runtime, err := wasm.New(ctx, a.storage.artifactProvider, wasm.Config{EnableLegacyEnv: false}, a.logger)
		if err != nil {
			a.logger.Error("failed to setup runtime", zap.Error(err))
			return fmt.Errorf("failed to setup runtime: %w", err)
		}
		a.runtime = runtime

		// materials depend on the runtime
		materialsProvider, materialsManager, err := a.setupMaterials(a.cfg)
		if err != nil {
			a.logger.Error("failed to setup materials", zap.Error(err))
			return fmt.Errorf("failed to setup materials: %w", err)
		}
		a.storage.materialProvider = materialsProvider
		a.storage.materialManager = materialsManager

		services, err := a.setupServices()
		if err != nil {
			a.logger.Error("failed to setup services", zap.Error(err))
			return fmt.Errorf("failed to setup services: %w", err)
		}
		a.services = services

		statsCollector, err := a.setupStatsCollector(a.cfg.StatsCollectionConfig)
		if err != nil {
			a.logger.Error("failed to setup stats collector", zap.Error(err))
			return fmt.Errorf("failed to setup stats collector: %w", err)
		}
		collectorCtx, collectorCancel := context.WithCancel(context.Background())
		a.statsCancel = collectorCancel
		a.statsCollector = statsCollector
		a.statsCollector.Start(collectorCtx)

		tokens, err := a.setupTokenComponents(ctx, a.cfg)
		if err != nil {
			a.logger.Error("failed to setup token components", zap.Error(err))
			return fmt.Errorf("failed to setup token components: %w", err)
		}
		a.tokens = tokens

		proxyServer, err := server.New(ctx, server.Params{
			Uow:       a.database.uow,
			Validator: a.tokens.validator,
			Issuer:    a.tokens.issuer,
			Observer:  a.statsCollector,
			Runtime:   a.runtime,
		}, a.logger)
		if err != nil {
			a.logger.Error("failed to create proxy server", zap.Error(err))
			return fmt.Errorf("failed to create proxy server: %w", err)
		}
		a.proxyServer = proxyServer
		a.services.proxyServerSvc.SetServer(proxyServer)
		a.services.proxyStatSvc.SetCollector(a.statsCollector)
		a.services.proxyConfigSvc.SetServer(proxyServer)

		a.proxyServer.ConfigureDeployments(a.services.deploymentSvc, 0, a.logger)

		rebuilder, err := a.configureRebuilder()
		if err != nil {
			a.logger.Error("failed to configure rebuilder", zap.Error(err))
			return fmt.Errorf("configure rebuilder: %w", err)
		}
		a.rebuilder = rebuilder

		if err := a.restoreEnabledRoutes(ctx, rebuilder); err != nil {
			a.logger.Error("failed to restore enabled routes", zap.Error(err))
			return fmt.Errorf("restore enabled routes: %w", err)
		}

		if err := a.services.proxyConfigSvc.Init(ctx); err != nil {
			a.logger.Error("failed to initialize proxy config", zap.Error(err))
			return fmt.Errorf("initialize proxy config: %w", err)
		}

		a.adminServer = admin.New(
			&admin.Dependencies{
				RouteSvc:              a.services.routeSvc,
				ProxyServer:           a.proxyServer,
				ConfigSvc:             a.services.proxyConfigSvc,
				ServerSvc:             a.services.proxyServerSvc,
				ProxyStatsSvc:         a.services.proxyStatSvc,
				RouteMethodSvc:        a.services.routeMethodSvc,
				RouteAuthSvc:          a.services.routeAuthSvc,
				AppSvc:                a.services.appSvc,
				AppVersionSvc:         a.services.appVersionSvc,
				DeploymentSvc:         a.services.deploymentSvc,
				DeploymentRevisionSvc: a.services.deploymentRevisionSvc,
				ProjectSvc:            a.services.projectSvc,
				MaterialSvc:           a.services.cryptoMaterialSvc,
				ObjectService:         a.services.artifactObjectSvc,
			},
			a.logger,
		)
		return nil
	})
}

func (a *App) restoreEnabledRoutes(ctx context.Context, rebuilder proxy.Rebuilder) error {
	enabled := true
	routes, err := a.database.uow.Routes().UnpaginatedList(ctx,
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
	if a.tokens.gcpKeyManagementClient != nil {
		if err := a.tokens.gcpKeyManagementClient.Close(); err != nil {
			a.logger.Error("failed to close GCP KMS client", zap.Error(err))
			if cleanupErr == nil {
				cleanupErr = err
			}
		}
	}
	if a.runtime != nil {
		if err := a.runtime.Close(ctx); err != nil {
			a.logger.Error("failed to close runtime", zap.Error(err))
			if cleanupErr == nil {
				cleanupErr = err
			}
		}
	}
	if a.database.db != nil {
		sqlDB, err := a.database.db.DB()
		if err != nil {
			a.logger.Error("failed to get underlying sql.DB", zap.Error(err))
			if cleanupErr == nil {
				cleanupErr = err
			}
		} else {
			if err := sqlDB.Close(); err != nil {
				a.logger.Error("failed to close database connection", zap.Error(err))
				if cleanupErr == nil {
					cleanupErr = err
				}
			}
		}
	}
	if a.cleanup != nil {
		a.cleanup()
	}
	return cleanupErr
}

func (a *App) cleanupWrapper(ctx context.Context, fn func(ctx context.Context) error) error {
	if err := fn(ctx); err != nil {
		a.logger.Error("an error occurred, cleaning up resources", zap.Error(err))
		if err := a.Cleanup(ctx); err != nil {
			a.logger.Error("failed to cleanup resources after an error", zap.Error(err))
		}
		return fmt.Errorf("an error occurred: %w", err)
	}
	return nil
}
