package app

import (
	"context"

	"github.com/mikhail5545/wasmforge/internal/database/uow"
	"github.com/mikhail5545/wasmforge/internal/proxy"
	"github.com/mikhail5545/wasmforge/internal/security/token"
	appservice "github.com/mikhail5545/wasmforge/internal/services/app"
	deploymentservice "github.com/mikhail5545/wasmforge/internal/services/deployment"
	objectservice "github.com/mikhail5545/wasmforge/internal/services/object"
	certservice "github.com/mikhail5545/wasmforge/internal/services/proxy/cert"
	configservice "github.com/mikhail5545/wasmforge/internal/services/proxy/config"
	serverservice "github.com/mikhail5545/wasmforge/internal/services/proxy/server"
	statsservice "github.com/mikhail5545/wasmforge/internal/services/proxy/stats"
	routeservice "github.com/mikhail5545/wasmforge/internal/services/route"
	routeauthservice "github.com/mikhail5545/wasmforge/internal/services/route/auth"
	routemethodservice "github.com/mikhail5545/wasmforge/internal/services/route/method"
	"go.uber.org/zap"
)

type Services struct {
	RouteSvc       *routeservice.Service
	RouteMethodSvc *routemethodservice.Service
	RouteAuthSvc   *routeauthservice.Service
	DeploymentSvc  *deploymentservice.Service
	AppSvc         *appservice.Service
	ObjectSvc      *objectservice.Service
	ProxyConfigSvc *configservice.Service
	ProxyServerSvc *serverservice.Service
	ProxyCertSvc   *certservice.Service
	ProxyStatsSvc  *statsservice.Service
	TokenValidator token.Validator
	TokenIssuer    token.Issuer
}

func (a *App) setupServices(_ context.Context) error {
	a.services = &Services{}
	a.services.RouteSvc = routeservice.New(routeservice.ServiceParams{
		RouteRepo: a.repos.RouteRepo, MethodRepo: a.repos.RouteMethodRepo,
		DeploymentRepo: a.repos.DeploymentRepo,
	}, a.logger)
	a.services.RouteMethodSvc = routemethodservice.New(routemethodservice.ServiceParams{
		RouteRepo: a.repos.RouteRepo, MethodRepo: a.repos.RouteMethodRepo,
	}, a.logger)
	a.services.RouteAuthSvc = routeauthservice.New(routeauthservice.ServiceParams{
		UOW: uow.New(a.db), Transactor: uow.NewTransactor(a.db),
	}, a.logger)
	a.services.AppSvc = appservice.New(appservice.ServiceParams{
		AppRepo: a.repos.AppRepo, AppVersionRepo: a.repos.AppVersionRepo,
		ProjectRepo: a.repos.ProjectRepo, DeploymentRepo: a.repos.DeploymentRepo,
	}, a.logger)
	a.services.ObjectSvc = objectservice.New(objectservice.ServiceParams{
		Manager: a.artifactManager, ObjectRepo: a.repos.ObjectRepo,
		AppVersionRepo: a.repos.AppVersionRepo,
	}, a.logger)
	a.services.DeploymentSvc = deploymentservice.New(deploymentservice.ServiceParams{
		DeploymentRepo: a.repos.DeploymentRepo, AppRepo: a.repos.AppRepo,
		RevisionRepo: a.repos.RevisionRepo, ObjectRepo: a.repos.ObjectRepo,
		AppVersionRepo: a.repos.AppVersionRepo, Runtime: a.runtime,
	}, a.logger)
	a.services.ProxyConfigSvc = configservice.New(a.proxyServer, a.repos.ProxyConfigRepo, a.logger)
	a.services.ProxyCertSvc = certservice.New(a.proxyServer, a.repos.ProxyConfigRepo, a.uploadsManager, a.logger)
	a.services.ProxyStatsSvc = statsservice.New(a.repos.ProxyStatsRepo, a.statsCollector, a.logger)
	a.services.ProxyServerSvc = serverservice.New(a.proxyServer, a.services.ProxyCertSvc, a.repos.ProxyConfigRepo, a.logger)
	return nil
}

func (a *App) configureRebuilder() proxy.Rebuilder {
	rebuilder := proxy.NewRebuilder(a.repos.RouteRepo, a.proxyServer.PipelineFactory(), a.proxyServer.PipelineAuthenticator())
	a.services.RouteSvc.ConfigureRebuilder(rebuilder)
	a.services.RouteMethodSvc.ConfigureRebuilder(rebuilder)
	a.services.RouteAuthSvc.ConfigureRebuilder(rebuilder)
	a.services.DeploymentSvc.ConfigureRebuilder(rebuilder)
	return rebuilder
}
