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
	versionhandler "github.com/mikhail5545/wasmforge/internal/admin/handlers/app/version"
	deploymenthandler "github.com/mikhail5545/wasmforge/internal/admin/handlers/deployment"
	revisionhandler "github.com/mikhail5545/wasmforge/internal/admin/handlers/deployment/revision"
	materialhandler "github.com/mikhail5545/wasmforge/internal/admin/handlers/material"
	objecthandler "github.com/mikhail5545/wasmforge/internal/admin/handlers/object"
	projecthandler "github.com/mikhail5545/wasmforge/internal/admin/handlers/project"
	cfghandler "github.com/mikhail5545/wasmforge/internal/admin/handlers/proxy/config"
	serverhandler "github.com/mikhail5545/wasmforge/internal/admin/handlers/proxy/server"
	statshandler "github.com/mikhail5545/wasmforge/internal/admin/handlers/proxy/stats"
	routehandler "github.com/mikhail5545/wasmforge/internal/admin/handlers/route"
	authhandler "github.com/mikhail5545/wasmforge/internal/admin/handlers/route/auth"
	routemethodhandler "github.com/mikhail5545/wasmforge/internal/admin/handlers/route/method"
	"github.com/mikhail5545/wasmforge/internal/proxy/server"
	appservice "github.com/mikhail5545/wasmforge/internal/services/app"
	versionservice "github.com/mikhail5545/wasmforge/internal/services/app/version"
	deploymentservice "github.com/mikhail5545/wasmforge/internal/services/deployment"
	revisionservice "github.com/mikhail5545/wasmforge/internal/services/deployment/revision"
	materialservice "github.com/mikhail5545/wasmforge/internal/services/material"
	objectservice "github.com/mikhail5545/wasmforge/internal/services/object"
	projectservice "github.com/mikhail5545/wasmforge/internal/services/project"
	cfgservice "github.com/mikhail5545/wasmforge/internal/services/proxy/config"
	serverservice "github.com/mikhail5545/wasmforge/internal/services/proxy/server"
	statsservice "github.com/mikhail5545/wasmforge/internal/services/proxy/stats"
	routeservice "github.com/mikhail5545/wasmforge/internal/services/route"
	authservice "github.com/mikhail5545/wasmforge/internal/services/route/auth"
	routemethodsvc "github.com/mikhail5545/wasmforge/internal/services/route/method"
)

type (
	Dependencies struct {
		RouteSvc              *routeservice.Service
		ProxyServer           *server.Server
		ConfigSvc             *cfgservice.Service
		ServerSvc             *serverservice.Service
		ProxyStatsSvc         *statsservice.Service
		RouteMethodSvc        *routemethodsvc.Service
		RouteAuthSvc          *authservice.Service
		AppSvc                *appservice.Service
		AppVersionSvc         *versionservice.Service
		DeploymentSvc         *deploymentservice.Service
		DeploymentRevisionSvc *revisionservice.Service
		ProjectSvc            *projectservice.Service
		MaterialSvc           *materialservice.Service
		ObjectService         *objectservice.Service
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
	r.registerAppVersionRoutes(e)
	r.registerDeploymentRoutes(e)
	r.registerProjectRoutes(e)
}

func (r *router) registerAppVersionRoutes(e *echo.Group) {
	versionsHandler := versionhandler.New(r.deps.AppVersionSvc)

	apps := e.Group("/apps")
	apps.GET("/:appRef/versions", versionsHandler.List)
	apps.GET("/:appRef/versions/:versionRef", versionsHandler.Get)
	apps.POST("/:appId/versions", versionsHandler.Create)
	apps.DELETE("/:appId/versions/:versionId", versionsHandler.Delete)
}

func (r *router) registerDeploymentRoutes(e *echo.Group) {
	deploymentsHandler := deploymenthandler.New(r.deps.DeploymentSvc)
	revisionsHandler := revisionhandler.New(r.deps.DeploymentRevisionSvc)

	deployments := e.Group("/deployments")

	deployments.GET("", deploymentsHandler.List)
	deployments.GET("/:deploymentId", deploymentsHandler.Get)
	deployments.POST("", deploymentsHandler.Create)
	deployments.PATCH("/:deploymentId", deploymentsHandler.Update)
	deployments.POST("/:deploymentId/enable", deploymentsHandler.Enable)
	deployments.POST("/:deploymentId/disable", deploymentsHandler.Disable)
	deployments.POST("/:deploymentId/rollback", deploymentsHandler.Rollback)
	deployments.DELETE("/:deploymentId", deploymentsHandler.Delete)
	deployments.PUT("/:deploymentId/execution-limits", deploymentsHandler.CreateOrReplaceExecutionLimits)
	deployments.PUT("/:deploymentId/failure-response", deploymentsHandler.CreateOrReplaceFailureResponse)
	deployments.DELETE("/:deploymentId/execution-limits", deploymentsHandler.DeleteExecutionLimits)
	deployments.DELETE("/:deploymentId/failure-response", deploymentsHandler.DeleteFailureResponse)

	deployments.GET("/:deploymentId/revisions", revisionsHandler.List)
	deployments.GET("/:deploymentId/revisions/:revisionId", revisionsHandler.Get)
}

func (r *router) registerProjectRoutes(e *echo.Group) {
	projectsHandler := projecthandler.New(r.deps.ProjectSvc)
	appsHandler := apphandler.New(r.deps.AppSvc)
	materialsHandler := materialhandler.New(r.deps.MaterialSvc)
	objectsHandler := objecthandler.New(r.deps.ObjectService)

	projects := e.Group("/projects")
	projects.GET("", projectsHandler.List)
	projects.GET("/:projectRef", projectsHandler.Get)
	projects.POST("", projectsHandler.Create)
	projects.PATCH("/:projectId", projectsHandler.Update)
	projects.POST("/:projectId/archive", projectsHandler.Archive)
	projects.POST("/:projectId/restore", projectsHandler.Restore)
	projects.DELETE("/:projectId", projectsHandler.Delete)

	// ProjectRef - UUID or Slug, ProjectId - UUID only
	projects.GET("/:projectRef/apps", appsHandler.List)
	projects.GET("/:projectRef/apps/:appRef", appsHandler.Get)
	projects.POST("/:projectId/apps", appsHandler.Create)
	projects.PATCH("/:projectId/apps/:appId", appsHandler.Update)
	projects.POST("/:projectId/apps/:appId/archive", appsHandler.Archive)
	projects.POST("/:projectId/apps/:appId/restore", appsHandler.Restore)
	projects.DELETE("/:projectId/apps/:appId", appsHandler.Delete)

	projects.GET("/:projectRef/materials", materialsHandler.List)
	projects.GET("/:projectRef/materials/:materialId", materialsHandler.Get)
	projects.POST("/:projectId/materials", materialsHandler.Upload)
	projects.DELETE("/:projectId/materials/:materialId", materialsHandler.Delete)

	projects.GET("/:projectRef/objects", objectsHandler.List)
	projects.GET("/:projectRef/objects/:objectId", objectsHandler.Get)
	projects.POST("/:projectId/objects", objectsHandler.Upload)
	projects.DELETE("/:projectId/objects/:objectId", objectsHandler.Delete)
}

func (r *router) registerProxy(e *echo.Group) {
	proxy := e.Group("/proxy")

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
}

func (r *router) registerRouteRoutes(e *echo.Group) {
	routeHandler := routehandler.New(r.deps.RouteSvc)
	authHandler := authhandler.New(r.deps.RouteAuthSvc)
	routeMethodHandler := routemethodhandler.New(r.deps.RouteMethodSvc)
	routes := e.Group("/routes")

	routes.GET("/:routeRef", routeHandler.Get)
	routes.GET("", routeHandler.List)
	routes.POST("", routeHandler.Create)
	routes.POST("/:routeId/enable", routeHandler.Enable)
	routes.POST("/:routeId/disable", routeHandler.Disable)
	routes.PATCH("/:routeId", routeHandler.Update)
	routes.DELETE("/:routeId", routeHandler.Delete)

	routes.GET("/:routeId/methods", routeMethodHandler.List)
	routes.GET("/:routeId/methods/:methodId", routeMethodHandler.Get)
	routes.POST("/:routeId/methods", routeMethodHandler.Set)
	routes.DELETE("/:routeId/methods/:methodId", routeMethodHandler.Delete)
	routes.DELETE("/:routeId/methods", routeMethodHandler.DeleteAll)

	routes.GET("/:routeId/auth", authHandler.Get)
	routes.POST("/:routeId/auth", authHandler.Create)
	routes.PUT("/:routeId/auth", authHandler.Update)
	routes.POST("/:routeId/auth/enable", authHandler.Enable)
	routes.POST("/:routeId/auth/disable", authHandler.Disable)
	routes.DELETE("/:routeId/auth", authHandler.Delete)
}
