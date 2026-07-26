package app

import (
	"context"
	"fmt"

	deploymentrepo "github.com/mikhail5545/wasmforge/internal/database/deployment"
	routepluginrepo "github.com/mikhail5545/wasmforge/internal/database/route/plugin"
	routemodel "github.com/mikhail5545/wasmforge/internal/models/route"
	routepluginmodel "github.com/mikhail5545/wasmforge/internal/models/route/plugins"
	"github.com/mikhail5545/wasmforge/internal/proxy"
	"github.com/mikhail5545/wasmforge/internal/proxy/pipeline"
	"gorm.io/gorm"
)

// migrationFactory keeps legacy routes operational while making deployment
// records the durable cutover boundary. Once a route has any deployment,
// disabled or enabled, route and plugin mutations rebuild the new pipeline and
// never silently fall back to legacy route_plugins.
type migrationFactory struct {
	legacy      proxy.Factory
	deployments deploymentrepo.Repository
	pipeline    *proxy.PipelineFactory
	auth        pipeline.Authenticator
	db          *gorm.DB
}

func (f migrationFactory) Assemble(ctx context.Context, route *routemodel.Route, plugins []*routepluginmodel.RoutePlugin) error {
	route, err := f.withMethods(ctx, route)
	if err != nil {
		return err
	}
	migrated, err := f.isMigrated(ctx, route)
	if err != nil {
		return err
	}
	if migrated {
		return f.pipeline.Assemble(ctx, route, f.auth)
	}
	return f.legacy.Assemble(ctx, route, plugins)
}

func (f migrationFactory) Reassemble(ctx context.Context, route *routemodel.Route, plugins []*routepluginmodel.RoutePlugin) error {
	route, err := f.withMethods(ctx, route)
	if err != nil {
		return err
	}
	migrated, err := f.isMigrated(ctx, route)
	if err != nil {
		return err
	}
	if migrated {
		return f.pipeline.Assemble(ctx, route, f.auth)
	}
	return f.legacy.Reassemble(ctx, route, plugins)
}

func (f migrationFactory) withMethods(ctx context.Context, route *routemodel.Route) (*routemodel.Route, error) {
	if route == nil {
		return nil, fmt.Errorf("route is required")
	}
	var hydrated routemodel.Route
	if err := f.db.WithContext(ctx).Preload("Methods").First(&hydrated, "id = ?", route.ID).Error; err != nil {
		return nil, fmt.Errorf("load route methods: %w", err)
	}
	return &hydrated, nil
}

func (f migrationFactory) Disassemble(path string) error {
	if f.pipeline.Owns(path) {
		return f.pipeline.Disassemble(path)
	}
	return f.legacy.Disassemble(path)
}

func (f migrationFactory) isMigrated(ctx context.Context, route *routemodel.Route) (bool, error) {
	if route == nil {
		return false, fmt.Errorf("route is required")
	}
	deployments, err := f.deployments.ListByRoute(ctx, route.ID)
	if err != nil {
		return false, fmt.Errorf("list route deployments: %w", err)
	}
	return len(deployments) > 0, nil
}

func (a *App) configureMigrationFactory() proxy.Factory {
	return migrationFactory{
		legacy:      a.proxyServer.Factory(),
		deployments: a.repos.DeploymentRepo,
		pipeline:    a.proxyServer.PipelineFactory(),
		auth:        a.proxyServer.PipelineAuthenticator(),
		db:          a.db,
	}
}

func (a *App) restoreEnabledRoutes(ctx context.Context, factory proxy.Factory) error {
	var routes []*routemodel.Route
	if err := a.db.WithContext(ctx).Preload("Methods").Where("enabled = ?", true).Find(&routes).Error; err != nil {
		return fmt.Errorf("list enabled routes: %w", err)
	}
	for _, route := range routes {
		plugins, err := a.repos.RoutePluginRepo.UnpaginatedList(
			ctx,
			routepluginrepo.WithRouteIDs(route.ID),
			routepluginrepo.WithPreloads(routepluginrepo.PreloadPlugin),
		)
		if err != nil {
			return fmt.Errorf("list legacy plugins for route %s: %w", route.ID, err)
		}
		if err := factory.Assemble(ctx, route, plugins); err != nil {
			return fmt.Errorf("restore route %s: %w", route.ID, err)
		}
	}
	return nil
}
