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

package admin

import (
	"github.com/labstack/echo/v5"
	apphandler "github.com/mikhail5545/wasmforge/internal/admin/handlers/app"
	authcfghandler "github.com/mikhail5545/wasmforge/internal/admin/handlers/auth/config"
	keyhandler "github.com/mikhail5545/wasmforge/internal/admin/handlers/auth/key"
	deploymenthandler "github.com/mikhail5545/wasmforge/internal/admin/handlers/deployment"
	pluginhandler "github.com/mikhail5545/wasmforge/internal/admin/handlers/plugin"
	certhandler "github.com/mikhail5545/wasmforge/internal/admin/handlers/proxy/cert"
	cfghandler "github.com/mikhail5545/wasmforge/internal/admin/handlers/proxy/config"
	serverhandler "github.com/mikhail5545/wasmforge/internal/admin/handlers/proxy/server"
	statshandler "github.com/mikhail5545/wasmforge/internal/admin/handlers/proxy/stats"
	routehandler "github.com/mikhail5545/wasmforge/internal/admin/handlers/route"
	routemethodhandler "github.com/mikhail5545/wasmforge/internal/admin/handlers/route/method"
	routepluginhandler "github.com/mikhail5545/wasmforge/internal/admin/handlers/route/plugin"
	"github.com/mikhail5545/wasmforge/internal/proxy/server"
	appservice "github.com/mikhail5545/wasmforge/internal/services/app"
	configsvc "github.com/mikhail5545/wasmforge/internal/services/auth/config"
	keyservice "github.com/mikhail5545/wasmforge/internal/services/auth/key"
	deploymentservice "github.com/mikhail5545/wasmforge/internal/services/deployment"
	pluginservice "github.com/mikhail5545/wasmforge/internal/services/plugin"
	certservice "github.com/mikhail5545/wasmforge/internal/services/proxy/cert"
	cfgservice "github.com/mikhail5545/wasmforge/internal/services/proxy/config"
	serverservice "github.com/mikhail5545/wasmforge/internal/services/proxy/server"
	statsservice "github.com/mikhail5545/wasmforge/internal/services/proxy/stats"
	routeservice "github.com/mikhail5545/wasmforge/internal/services/route"
	routemethodsvc "github.com/mikhail5545/wasmforge/internal/services/route/method"
	routepluginservice "github.com/mikhail5545/wasmforge/internal/services/route/plugin"
)

type (
	Dependencies struct {
		PluginSvc      *pluginservice.Service
		RoutePluginSvc *routepluginservice.Service
		RouteSvc       *routeservice.Service
		AuthConfigSvc  *configsvc.Service
		AuthKeySvc     *keyservice.Service
		ProxyServer    *server.Server
		CertSvc        *certservice.Service
		ConfigSvc      *cfgservice.Service
		ServerSvc      *serverservice.Service
		ProxyStatsSvc  *statsservice.Service
		RouteMethodSvc *routemethodsvc.Service
		AppSvc         *appservice.Service
		DeploymentSvc  *deploymentservice.Service
	}

	router struct {
		deps *Dependencies
	}
)

func newRouter(deps *Dependencies) *router {
	return &router{
		deps: deps,
	}
}

func (r *router) register(e *echo.Group) {
	e.GET("/health", func(c *echo.Context) error {
		return c.JSON(200, map[string]string{"status": "healthy"})
	})

	r.registerProxy(e)
	r.registerRouteRoutes(e)
	r.registerRoutePluginRoutes(e)
	r.registerPluginRoutes(e)
	r.registerAppRoutes(e)
	r.registerAuthRoutes(e)
}

func (r *router) registerAppRoutes(e *echo.Group) {
	appsHandler := apphandler.New(r.deps.AppSvc)
	apps := e.Group("/apps")
	apps.GET("", appsHandler.List)
	apps.GET("/:id", appsHandler.Get)
	apps.POST("", appsHandler.Create)
	apps.POST("/:id/versions", appsHandler.UploadVersion)

	deploymentsHandler := deploymenthandler.New(r.deps.DeploymentSvc)
	deployments := e.Group("/deployments")
	deployments.GET("", deploymentsHandler.List)
	deployments.POST("", deploymentsHandler.Create)
	deployments.PUT("/:id", deploymentsHandler.Update)
	deployments.POST("/:id/enable", deploymentsHandler.Enable)
	deployments.POST("/:id/disable", deploymentsHandler.Disable)
	deployments.GET("/:id/revisions", deploymentsHandler.Revisions)
	deployments.POST("/:id/rollback", deploymentsHandler.Rollback)
	deployments.DELETE("/:id", deploymentsHandler.Delete)
}

func (r *router) registerProxy(e *echo.Group) {
	proxy := e.Group("/proxy")

	certHandler := certhandler.New(r.deps.CertSvc)
	certsGroup := proxy.Group("/certs")
	certsGroup.POST("", certHandler.Upload)
	certsGroup.DELETE("", certHandler.Remove)
	certsGroup.POST("/generate", certHandler.Generate)

	serverHandler := serverhandler.New(r.deps.ServerSvc)
	serverGroup := proxy.Group("/server")
	serverGroup.POST("/start", serverHandler.Start)
	serverGroup.POST("/stop", serverHandler.Stop)
	serverGroup.POST("/restart", serverHandler.Restart)

	configHandler := cfghandler.New(r.deps.ConfigSvc)
	configGroup := proxy.Group("/config")
	configGroup.GET("", configHandler.Get)
	configGroup.PATCH("", configHandler.Update)

	statsHandler := statshandler.New(r.deps.ProxyStatsSvc)
	statsGroup := proxy.Group("/stats")
	statsGroup.GET("/overview", statsHandler.Overview)
	statsGroup.GET("/routes", statsHandler.Routes)
	statsGroup.GET("/timeseries", statsHandler.Timeseries)
	statsGroup.GET("/route", statsHandler.RouteSummary)
	statsGroup.GET("/route/plugins", statsHandler.RoutePlugins)
}

func (r *router) registerRouteRoutes(e *echo.Group) {
	routeHandler := routehandler.New(r.deps.RouteSvc)
	routeMethodHandler := routemethodhandler.New(r.deps.RouteMethodSvc)
	routes := e.Group("/routes")

	routes.GET("/:id", routeHandler.Get)
	routes.GET("", routeHandler.List)
	routes.POST("", routeHandler.Create)
	routes.POST("/:id/enable", routeHandler.Enable)
	routes.POST("/:id/disable", routeHandler.Disable)
	routes.PATCH("/:id", routeHandler.Update)
	routes.DELETE("/:id", routeHandler.Delete)

	routes.GET("/:route_id/methods/:method", routeMethodHandler.Get)
	routes.GET("/:route_id/methods", routeMethodHandler.List)
	routes.POST("/:route_id/methods", routeMethodHandler.Set)
	routes.DELETE("/:route_id/methods/:method", routeMethodHandler.Delete)
}

func (r *router) registerRoutePluginRoutes(e *echo.Group) {
	routePluginHandler := routepluginhandler.New(r.deps.RoutePluginSvc)
	routePlugins := e.Group("/route-plugins")
	routePlugins.Use(legacyResourceDeprecation("/api/deployments"))

	routePlugins.GET("/:id", routePluginHandler.Get)
	routePlugins.GET("", routePluginHandler.List)
	routePlugins.POST("", routePluginHandler.Create)
	routePlugins.PATCH("/:id", routePluginHandler.Update)
	routePlugins.DELETE("/:id", routePluginHandler.Delete)
}

func (r *router) registerPluginRoutes(e *echo.Group) {
	pluginHandler := pluginhandler.New(r.deps.PluginSvc)
	plugins := e.Group("/plugins")
	plugins.Use(legacyResourceDeprecation("/api/apps"))

	plugins.GET("/:id", pluginHandler.Get)
	plugins.GET("", pluginHandler.List)
	plugins.POST("", pluginHandler.Create)
	plugins.DELETE("/:id", pluginHandler.Delete)
}

func legacyResourceDeprecation(successor string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Response().Header().Set("Deprecation", "true")
			c.Response().Header().Set("Link", "<"+successor+">; rel=\"successor-version\"")
			return next(c)
		}
	}
}

func (r *router) registerAuthRoutes(e *echo.Group) {
	configHandler := authcfghandler.New(r.deps.AuthConfigSvc)
	keyHandler := keyhandler.New(r.deps.AuthKeySvc)

	authGroup := e.Group("/auth")
	authGroup.GET("/routes/:route_id/config", configHandler.Get)
	authGroup.PUT("/routes/:route_id/config", configHandler.Set)
	authGroup.DELETE("/routes/:route_id/config", configHandler.Delete)
	authGroup.POST("/validate", configHandler.ValidateToken)

	authGroup.GET("/keys", keyHandler.List)
	authGroup.GET("/keys/:kid", keyHandler.Get)
	authGroup.POST("/keys", keyHandler.Create)
	authGroup.POST("/keys/generate", keyHandler.Generate)
	authGroup.DELETE("/keys/:kid", keyHandler.Delete)
}
