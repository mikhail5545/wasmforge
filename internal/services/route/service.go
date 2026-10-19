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

package route

import (
	"context"
	"errors"
	"fmt"

	"github.com/mikhail5545/wasmforge/internal/database"
	deploymentrepo "github.com/mikhail5545/wasmforge/internal/database/deployment"
	routerepo "github.com/mikhail5545/wasmforge/internal/database/route"
	"github.com/mikhail5545/wasmforge/internal/database/uow"
	inerrors "github.com/mikhail5545/wasmforge/internal/errors"
	routemodel "github.com/mikhail5545/wasmforge/internal/models/route"
	"github.com/mikhail5545/wasmforge/internal/proxy"
	"go.uber.org/zap"
)

type Service struct {
	uow        uow.UnitOfWork
	transactor uow.Transactor
	rebuilder  proxy.Rebuilder
	logger     *zap.Logger
}

type ServiceParams struct {
	Uow        uow.UnitOfWork
	Transactor uow.Transactor
}

func (s *Service) SetRebuilder(rebuilder proxy.Rebuilder) {
	s.rebuilder = rebuilder
}

func New(params ServiceParams, logger *zap.Logger) (*Service, error) {
	if params.Uow == nil {
		return nil, fmt.Errorf("unit of work is required")
	}
	if params.Transactor == nil {
		return nil, fmt.Errorf("transactor is required")
	}
	return &Service{
		uow:        params.Uow,
		transactor: params.Transactor,
		logger:     logger.Named("route-service"),
	}, nil
}

func (s *Service) Get(ctx context.Context, cmd GetCommand) (*routemodel.Route, error) {
	if err := cmd.Validate(); err != nil {
		return nil, inerrors.NewValidationError("", err)
	}
	id, err := disambiguateIdentifier(cmd)
	if err != nil {
		return nil, err
	}
	route, err := s.uow.Routes().Get(ctx, id)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, inerrors.NewNotFoundError("Route not found.")
		}
		s.logger.Error("failed to get route", zap.Error(err))
		return nil, fmt.Errorf("failed to retrieve route: %w", err)
	}
	return route, nil
}

func (s *Service) List(ctx context.Context, cmd ListCommand) ([]*routemodel.Route, string, error) {
	if err := cmd.Validate(); err != nil {
		return nil, "", inerrors.NewValidationError("", err)
	}
	opt := []routerepo.FilterOption{
		routerepo.WithIDs(cmd.IDs...),
		routerepo.WithPaths(cmd.Paths...),
		routerepo.WithTargetURLs(cmd.TargetURLs...),
		routerepo.WithEnabled(cmd.Enabled),
		routerepo.WithOrder(cmd.OrderField, cmd.OrderDirection),
		routerepo.WithPagination(cmd.PageSize, cmd.PageToken),
	}
	if cmd.Search != nil {
		opt = append(opt, routerepo.WithSearch(*cmd.Search))
	}
	routes, token, err := s.uow.Routes().List(ctx, opt...)
	if err != nil {
		s.logger.Error("failed to list routes", zap.Error(err))
		return nil, "", fmt.Errorf("failed to retrieve routes: %w", err)
	}
	return routes, token, nil
}

func (s *Service) Create(ctx context.Context, cmd CreateCommand) (*routemodel.Route, error) {
	if err := cmd.Validate(); err != nil {
		return nil, inerrors.NewValidationError("", err)
	}

	var created *routemodel.Route
	err := s.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		route := &routemodel.Route{
			Path:                  cmd.Path,
			TargetURL:             cmd.TargetURL,
			IdleConnTimeout:       cmd.IdleConnTimeout,
			ExpectContinueTimeout: cmd.ExpectContinueTimeout,
			TLSHandshakeTimeout:   cmd.TLSHandshakeTimeout,
			MaxIdleCons:           cmd.MaxIdleCons,
			MaxIdleConsPerHost:    cmd.MaxIdleConsPerHost,
			MaxConsPerHost:        cmd.MaxConsPerHost,
			ResponseHeaderTimeout: cmd.ResponseHeaderTimeout,
		}

		if err := txUow.Routes().Create(ctx, route); err != nil {
			if errors.Is(err, database.ErrDuplicatedKey) {
				return inerrors.NewAlreadyExistsError("Route with the same path already exists.")
			}
			s.logger.Error("failed to create route", zap.String("path", cmd.Path), zap.Error(err))
			return fmt.Errorf("failed to create route: %w", err)
		}

		if err := s.createMethods(ctx, txUow, route.ID, cmd); err != nil {
			return err
		}

		refetched, err := s.refetchRoute(ctx, txUow, route.ID)
		if err != nil {
			return err
		}
		created = refetched
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (s *Service) Update(ctx context.Context, cmd UpdateCommand) (*routemodel.Route, error) {
	if err := cmd.Validate(); err != nil {
		return nil, inerrors.NewValidationError("", err)
	}

	var updated *routemodel.Route
	err := s.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		route, err := s.getRoute(ctx, txUow, cmd.ID)
		if err != nil {
			return err
		}
		if route.Enabled {
			return inerrors.NewConflictError("Cannot update an enabled route, please disable it first.")
		}

		candidate, fields, err := applyPatch(route, cmd)
		if err != nil {
			return inerrors.NewValidationError("Failed to apply update.", err)
		}
		if err := candidate.Validate(); err != nil {
			return inerrors.NewValidationError("Invalid route data.", err)
		}

		if err := txUow.Routes().Update(ctx, fields, candidate, route.ID, route.Version); err != nil {
			if errors.Is(err, database.ErrDuplicatedKey) {
				return inerrors.NewAlreadyExistsError("Route with the same path already exists.")
			}
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return inerrors.NewConflictError("Route has been modified by another process, please retry.")
			}
			s.logger.Error("failed to update route", zap.String("route_id", route.ID.String()), zap.Error(err))
			return fmt.Errorf("failed to update route: %w", err)
		}

		updated, err = s.refetchRoute(ctx, txUow, route.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *Service) Enable(ctx context.Context, cmd EnableCommand) (*routemodel.Route, error) {
	if err := cmd.Validate(); err != nil {
		return nil, inerrors.NewValidationError("", err)
	}

	var enabled *routemodel.Route
	err := s.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		route, err := s.getRoute(ctx, txUow, cmd.ID)
		if err != nil {
			return err
		}
		if route.Enabled {
			return inerrors.NewConflictError("Route is already enabled.")
		}

		if err := txUow.Routes().Enable(ctx, route.ID, route.Version); err != nil {
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return inerrors.NewConflictError("Route has been modified by another process, please retry.")
			}
			s.logger.Error("failed to mark route as enabled", zap.String("route_id", route.ID.String()), zap.Error(err))
			return fmt.Errorf("failed to mark route as enabled: %w", err)
		}

		refetched, err := s.refetchRoute(ctx, txUow, route.ID)
		if err != nil {
			return err
		}

		if err := s.rebuilder.AssembleRoute(ctx, refetched); err != nil {
			s.logger.Error("failed to assemble route for enabling", zap.String("route_id", route.ID.String()), zap.Error(err))
			return fmt.Errorf("failed to assemble route for enabling: %w", err)
		}

		enabled = refetched
		return nil
	})
	if err != nil {
		return nil, err
	}
	return enabled, nil
}

func (s *Service) Disable(ctx context.Context, cmd DisableCommand) (*routemodel.Route, error) {
	if err := cmd.Validate(); err != nil {
		return nil, inerrors.NewValidationError("", err)
	}

	var disabled *routemodel.Route
	err := s.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		route, err := s.getRoute(ctx, txUow, cmd.ID)
		if err != nil {
			return err
		}
		if !route.Enabled {
			return inerrors.NewConflictError("Route is already disabled.")
		}

		if err := s.rebuilder.DisassembleRoute(route.Path); err != nil {
			s.logger.Error("failed to disassemble route for disabling", zap.String("route_id", route.ID.String()), zap.Error(err))
			return fmt.Errorf("failed to disassemble route for disabling: %w", err)
		}

		if err := txUow.Routes().Disable(ctx, route.ID, route.Version); err != nil {
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return inerrors.NewConflictError("Route has been modified by another process, please retry.")
			}
			s.logger.Error("failed to mark route as disabled", zap.String("route_id", route.ID.String()), zap.Error(err))
			return fmt.Errorf("failed to mark route as disabled: %w", err)
		}

		refetched, err := s.refetchRoute(ctx, txUow, route.ID)
		if err != nil {
			return err
		}
		disabled = refetched
		return nil
	})
	if err != nil {
		return nil, err
	}
	return disabled, nil
}

func (s *Service) Delete(ctx context.Context, cmd DeleteCommand) error {
	if err := cmd.Validate(); err != nil {
		return inerrors.NewValidationError("", err)
	}
	return s.transactor.WithinTransaction(ctx, func(txUow uow.UnitOfWork) error {
		route, err := s.getRoute(ctx, txUow, cmd.ID)
		if err != nil {
			return err
		}
		if route.Enabled {
			return inerrors.NewConflictError("Cannot delete an enabled route, please disable it first.")
		}

		activeDeployments, err := txUow.Deployments().Count(ctx, deploymentrepo.WithRouteIDs(route.ID), deploymentrepo.WithEnabled(true))
		if err != nil {
			s.logger.Error("failed to count active deployments for route", zap.String("route_id", route.ID.String()), zap.Error(err))
			return fmt.Errorf("failed to count active deployments for route: %w", err)
		}
		if activeDeployments > 0 {
			return inerrors.NewConflictError("Cannot delete route with active deployments.")
		}

		if _, err := txUow.Deployments().BatchDelete(ctx, deploymentrepo.WithRouteIDs(route.ID), deploymentrepo.WithForceBatch()); err != nil {
			s.logger.Error("failed to delete deployments for route", zap.String("route_id", route.ID.String()), zap.Error(err))
			return fmt.Errorf("failed to delete deployments for route: %w", err)
		}

		if err := txUow.Routes().Delete(ctx, route.ID, route.Version); err != nil {
			if errors.Is(err, database.ErrOptimisticLockConflict) {
				return inerrors.NewConflictError("Route has been modified by another process, please retry.")
			}
			s.logger.Error("failed to delete route", zap.String("route_id", route.ID.String()), zap.Error(err))
			return fmt.Errorf("failed to delete route: %w", err)
		}
		return nil
	})
}
