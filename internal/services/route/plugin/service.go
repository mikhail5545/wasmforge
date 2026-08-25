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

package plugin

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	pluginrepo "github.com/mikhail5545/wasmforge/internal/database/plugin"
	routerepo "github.com/mikhail5545/wasmforge/internal/database/route"
	routepluginrepo "github.com/mikhail5545/wasmforge/internal/database/route/plugin"
	serviceerrors "github.com/mikhail5545/wasmforge/internal/errors"
	routepluginmodel "github.com/mikhail5545/wasmforge/internal/models/route/plugins"
	"github.com/mikhail5545/wasmforge/internal/proxy"
	uuidutil "github.com/mikhail5545/wasmforge/internal/util/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type Service struct {
	repo         routepluginrepo.Repository
	routeRepo    routerepo.Repository
	pluginRepo   pluginrepo.Repository
	routeFactory proxy.Factory
	logger       *zap.Logger
}

type ServiceParams struct {
	RouteRepo    routerepo.Repository
	PluginRepo   pluginrepo.Repository
	RouteFactory proxy.Factory
}

func New(repo routepluginrepo.Repository, params ServiceParams, logger *zap.Logger) *Service {
	return &Service{
		repo:         repo,
		routeRepo:    params.RouteRepo,
		pluginRepo:   params.PluginRepo,
		routeFactory: params.RouteFactory,
		logger:       logger.With(zap.String("service", "route_plugin")),
	}
}

func (s *Service) Get(ctx context.Context, req *routepluginmodel.GetRequest) (*routepluginmodel.RoutePlugin, error) {
	if err := req.Validate(); err != nil {
		return nil, serviceerrors.NewValidationErrorUndetailed(err)
	}
	plugin, err := s.repo.Get(ctx, routepluginrepo.WithIDs(uuid.MustParse(req.ID)), routepluginrepo.WithPreloads(routepluginrepo.PreloadPlugin))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, serviceerrors.NewNotFoundErrorUndetailed(err)
		}
		s.logger.Error("failed to retrieve route plugin", zap.Error(err))
		return nil, fmt.Errorf("failed to retrieve route plugin: %w", err)
	}
	hydrateResolvedPluginVersion(plugin)
	return plugin, nil
}

func (s *Service) List(ctx context.Context, req *routepluginmodel.ListRequest) ([]*routepluginmodel.RoutePlugin, string, error) {
	if err := req.Validate(); err != nil {
		return nil, "", serviceerrors.NewValidationErrorUndetailed(err)
	}
	plugins, token, err := s.repo.List(ctx, routepluginrepo.WithIDs(uuidutil.MustParseSlice(req.IDs)...),
		routepluginrepo.WithRouteIDs(uuidutil.MustParseSlice(req.RouteIDs)...), routepluginrepo.WithPluginIDs(uuidutil.MustParseSlice(req.PluginIDs)...),
		routepluginrepo.WithPreloads(routepluginrepo.PreloadPlugin), routepluginrepo.WithOrder(req.OrderField, req.OrderDirection),
		routepluginrepo.WithPagination(req.PageSize, req.PageToken),
	)
	if err != nil {
		s.logger.Error("failed to retrieve route plugins", zap.Error(err))
		return nil, "", fmt.Errorf("failed to retrieve route plugins: %w", err)
	}
	for _, plugin := range plugins {
		hydrateResolvedPluginVersion(plugin)
	}
	return plugins, token, nil
}

func (s *Service) Create(ctx context.Context, req *routepluginmodel.CreateRequest) (*routepluginmodel.RoutePlugin, error) {
	if err := req.Validate(); err != nil {
		return nil, serviceerrors.NewValidationErrorUndetailed(err)
	}
	var routePlugin *routepluginmodel.RoutePlugin
	err := s.repo.DB().Transaction(func(tx *gorm.DB) error {
		txRepo := s.repo.WithTx(tx)
		txRouteRepo := s.routeRepo.WithTx(tx)
		txPluginRepo := s.pluginRepo.WithTx(tx)

		s.logger.Debug("creating route plugin", zap.String("route_id", req.RouteID), zap.String("plugin_id", req.PluginID))
		route, err := s.getRouteInTx(ctx, txRouteRepo, uuid.MustParse(req.RouteID))
		if err != nil {
			return err
		}

		plugin, err := s.getPluginInTx(ctx, txPluginRepo, uuid.MustParse(req.PluginID))
		if err != nil {
			return err
		}
		resolvedPlugin, err := s.resolvePluginForConstraintInTx(ctx, txPluginRepo, plugin.ID, req.VersionConstraint)
		if err != nil {
			return err
		}

		routePlugin = &routepluginmodel.RoutePlugin{
			RouteID:           route.ID,
			PluginID:          resolvedPlugin.ID,
			VersionConstraint: req.VersionConstraint,
			ExecutionOrder:    req.ExecutionOrder,
			Config:            req.Config,
		}

		if err := s.create(ctx, txRepo, routePlugin); err != nil {
			return err
		}
		routePlugin.Plugin = *resolvedPlugin
		hydrateResolvedPluginVersion(routePlugin)
		s.logger.Debug("route plugin created successfully", zap.String("route_plugin_id", routePlugin.ID.String()))

		if !route.Enabled {
			s.logger.Debug("route is disabled, skipping reassembly after plugin creation", zap.String("route_id", route.ID.String()))
			return nil
		}
		// Reassemble the route's middleware chain to include the new plugin
		if err := s.reassembleRouteInTx(ctx, txRepo, route); err != nil {
			// helper logs error, just return error
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return routePlugin, nil
}

func (s *Service) Update(ctx context.Context, req *routepluginmodel.UpdateRequest) (map[string]any, error) {
	if err := req.Validate(); err != nil {
		return nil, serviceerrors.NewValidationErrorUndetailed(err)
	}
	var updates map[string]any
	err := s.repo.DB().Transaction(func(tx *gorm.DB) error {
		txRepo := s.repo.WithTx(tx)
		txRouteRepo := s.routeRepo.WithTx(tx)
		txPluginRepo := s.pluginRepo.WithTx(tx)

		plugin, err := txRepo.Get(ctx, routepluginrepo.WithIDs(uuid.MustParse(req.ID)))
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return serviceerrors.NewNotFoundErrorUndetailed("route plugin not found")
			}
			s.logger.Error("failed to retrieve route plugin for update", zap.Error(err))
			return fmt.Errorf("failed to retrieve route plugin for update: %w", err)
		}

		targetPluginID := plugin.PluginID
		if req.PluginID != nil {
			targetPluginID = uuid.MustParse(*req.PluginID)
		}
		versionConstraint := plugin.VersionConstraint
		if req.VersionConstraint != nil {
			versionConstraint = *req.VersionConstraint
		}
		resolvedPlugin, err := s.resolvePluginForConstraintInTx(ctx, txPluginRepo, targetPluginID, versionConstraint)
		if err != nil {
			return err
		}

		updates = buildUpdates(plugin, req)
		if resolvedPlugin.ID != plugin.PluginID {
			updates["plugin_id"] = resolvedPlugin.ID
		}
		if versionConstraint != plugin.VersionConstraint {
			updates["version_constraint"] = versionConstraint
		}
		updatesToPersist := make(map[string]any, len(updates))
		for key, value := range updates {
			updatesToPersist[key] = value
		}
		if err := s.update(ctx, txRepo, plugin.ID, updatesToPersist); err != nil {
			return err
		}
		updates["plugin_id"] = resolvedPlugin.ID
		updates["version_constraint"] = versionConstraint
		updates["resolved_plugin_version"] = resolvedPlugin.Version

		route, err := s.getRouteInTx(ctx, txRouteRepo, plugin.RouteID)
		if err != nil {
			return err
		}
		if !route.Enabled {
			s.logger.Debug("route is disabled, skipping reassembly after plugin update", zap.String("route_id", route.ID.String()))
			return nil
		}

		// Reassemble the route's middleware chain to apply plugin updates
		return s.reassembleRouteInTx(ctx, txRepo, route)
	})
	if err != nil {
		return nil, err
	}
	return updates, nil
}

func (s *Service) Delete(ctx context.Context, req *routepluginmodel.DeleteRequest) error {
	if err := req.Validate(); err != nil {
		return serviceerrors.NewValidationErrorUndetailed(err)
	}
	return s.repo.DB().Transaction(func(tx *gorm.DB) error {
		txRepo := s.repo.WithTx(tx)

		s.logger.Debug("deleting route plugin", zap.String("route_plugin_id", req.ID))

		plugin, err := txRepo.Get(ctx, routepluginrepo.WithIDs(uuid.MustParse(req.ID)))
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return serviceerrors.NewNotFoundErrorUndetailed("route plugin not found")
			}
			s.logger.Error("failed to retrieve route plugin for deletion", zap.Error(err))
			return fmt.Errorf("failed to retrieve route plugin for deletion: %w", err)
		}

		route, err := s.getRouteInTx(ctx, s.routeRepo.WithTx(tx), plugin.RouteID)
		if err != nil {
			return err
		}

		if _, err := txRepo.Delete(ctx, routepluginrepo.WithIDs(plugin.ID)); err != nil {
			s.logger.Error("failed to delete route plugin", zap.Error(err))
			return fmt.Errorf("failed to delete route plugin: %w", err)
		}

		if !route.Enabled {
			s.logger.Debug("route is disabled, skipping reassembly after plugin deletion", zap.String("route_id", route.ID.String()))
			return nil
		}

		// Reassemble the route's middleware chain to remove the deleted plugin
		return s.reassembleRouteInTx(ctx, txRepo, route)
	})
}
