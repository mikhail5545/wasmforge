package app

import (
	"fmt"

	appservice "github.com/mikhail5545/wasmforge/internal/services/app"
	versionservice "github.com/mikhail5545/wasmforge/internal/services/app/version"
	deploymentservice "github.com/mikhail5545/wasmforge/internal/services/deployment"
	revisionservice "github.com/mikhail5545/wasmforge/internal/services/deployment/revision"
	materialservice "github.com/mikhail5545/wasmforge/internal/services/material"
	objectservice "github.com/mikhail5545/wasmforge/internal/services/object"
	projectservice "github.com/mikhail5545/wasmforge/internal/services/project"
	configservice "github.com/mikhail5545/wasmforge/internal/services/proxy/config"
	"github.com/mikhail5545/wasmforge/internal/services/proxy/server"
	statsservice "github.com/mikhail5545/wasmforge/internal/services/proxy/stats"
	routeservice "github.com/mikhail5545/wasmforge/internal/services/route"
	authservice "github.com/mikhail5545/wasmforge/internal/services/route/auth"
	methodservice "github.com/mikhail5545/wasmforge/internal/services/route/method"
	"go.uber.org/zap"
)

type serviceComponents struct {
	appSvc                *appservice.Service
	appVersionSvc         *versionservice.Service
	deploymentSvc         *deploymentservice.Service
	deploymentRevisionSvc *revisionservice.Service
	cryptoMaterialSvc     *materialservice.Service
	artifactObjectSvc     *objectservice.Service
	projectSvc            *projectservice.Service
	proxyConfigSvc        *configservice.Service
	proxyServerSvc        *server.Service
	proxyStatSvc          *statsservice.Service
	routeSvc              *routeservice.Service
	routeAuthSvc          *authservice.Service
	routeMethodSvc        *methodservice.Service
}

func (a *App) setupServices() (serviceComponents, error) {
	components := serviceComponents{}
	var err error

	components.appSvc, err = appservice.New(appservice.ServiceParams{
		Uow:        a.database.uow,
		Transactor: a.database.transactor,
	}, a.logger)
	if err != nil {
		a.logger.Error("failed to create app service", zap.Error(err))
		return serviceComponents{}, fmt.Errorf("failed to create app service: %w", err)
	}

	components.appVersionSvc, err = versionservice.New(versionservice.ServiceParams{
		Uow:        a.database.uow,
		Transactor: a.database.transactor,
	}, a.logger)
	if err != nil {
		a.logger.Error("failed to create app version service", zap.Error(err))
		return serviceComponents{}, fmt.Errorf("failed to create app version service: %w", err)
	}

	components.deploymentSvc, err = deploymentservice.New(deploymentservice.ServiceParams{
		Runtime:    a.runtime,
		Uow:        a.database.uow,
		Transactor: a.database.transactor,
	}, a.logger)
	if err != nil {
		a.logger.Error("failed to create deployment service", zap.Error(err))
		return serviceComponents{}, fmt.Errorf("failed to create deployment service: %w", err)
	}

	components.deploymentRevisionSvc, err = revisionservice.New(a.database.uow, a.logger)
	if err != nil {
		a.logger.Error("failed to create deployment revision service", zap.Error(err))
		return serviceComponents{}, fmt.Errorf("failed to create deployment revision service: %w", err)
	}

	components.cryptoMaterialSvc, err = materialservice.New(a.database.uow, a.storage.materialManager, a.logger)
	if err != nil {
		a.logger.Error("failed to create crypto material service", zap.Error(err))
		return serviceComponents{}, fmt.Errorf("failed to create crypto material service: %w", err)
	}

	components.artifactObjectSvc, err = objectservice.New(objectservice.ServiceParams{
		Uow:        a.database.uow,
		Transactor: a.database.transactor,
		Manager:    a.storage.artifactManager,
	}, a.logger)
	if err != nil {
		a.logger.Error("failed to create artifact object service", zap.Error(err))
		return serviceComponents{}, fmt.Errorf("failed to create artifact object service: %w", err)
	}

	components.projectSvc, err = projectservice.New(projectservice.ServiceParams{
		Uow:        a.database.uow,
		Transactor: a.database.transactor,
	}, a.logger)
	if err != nil {
		a.logger.Error("failed to create project service", zap.Error(err))
		return serviceComponents{}, fmt.Errorf("failed to create project service: %w", err)
	}

	components.proxyConfigSvc, err = configservice.New(configservice.ServiceParams{
		Uow:        a.database.uow,
		Transactor: a.database.transactor,
	}, a.logger)
	if err != nil {
		a.logger.Error("failed to create proxy config service", zap.Error(err))
		return serviceComponents{}, fmt.Errorf("failed to create proxy config service: %w", err)
	}

	components.proxyServerSvc, err = server.New(a.storage.materialProvider, a.database.uow, a.logger)
	if err != nil {
		a.logger.Error("failed to create proxy server service", zap.Error(err))
		return serviceComponents{}, fmt.Errorf("failed to create proxy server service: %w", err)
	}

	components.proxyStatSvc, err = statsservice.New(a.database.uow, a.logger)
	if err != nil {
		a.logger.Error("failed to create proxy stats service", zap.Error(err))
		return serviceComponents{}, fmt.Errorf("failed to create proxy stats service: %w", err)
	}

	components.routeSvc, err = routeservice.New(routeservice.ServiceParams{
		Uow:        a.database.uow,
		Transactor: a.database.transactor,
	}, a.logger)
	if err != nil {
		a.logger.Error("failed to create route service", zap.Error(err))
		return serviceComponents{}, fmt.Errorf("failed to create route service: %w", err)
	}

	components.routeAuthSvc, err = authservice.New(authservice.ServiceParams{
		Uow:        a.database.uow,
		Transactor: a.database.transactor,
	}, a.logger)
	if err != nil {
		a.logger.Error("failed to create route auth service", zap.Error(err))
		return serviceComponents{}, fmt.Errorf("failed to create route auth service: %w", err)
	}

	components.routeMethodSvc, err = methodservice.New(methodservice.ServiceParams{
		Uow:        a.database.uow,
		Transactor: a.database.transactor,
	}, a.logger)
	if err != nil {
		a.logger.Error("failed to create route method service", zap.Error(err))
		return serviceComponents{}, fmt.Errorf("failed to create route method service: %w", err)
	}
	return components, nil
}
