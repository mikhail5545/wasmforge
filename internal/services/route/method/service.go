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

package method

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/mikhail5545/wasmforge/internal/database"
	routerepo "github.com/mikhail5545/wasmforge/internal/database/route"
	methodrepo "github.com/mikhail5545/wasmforge/internal/database/route/method"
	inerrors "github.com/mikhail5545/wasmforge/internal/errors"
	methodmodel "github.com/mikhail5545/wasmforge/internal/models/route/method"
	"github.com/mikhail5545/wasmforge/internal/proxy"
	"go.uber.org/zap"
	"gorm.io/datatypes"
)

type Service struct {
	routeRepo  routerepo.Repository
	methodRepo methodrepo.Repository
	rebuilder  proxy.Rebuilder
	logger     *zap.Logger
}

type ServiceParams struct {
	RouteRepo  routerepo.Repository
	MethodRepo methodrepo.Repository
	Rebuilder  proxy.Rebuilder
}

func (s *Service) ConfigureRebuilder(rebuilder proxy.Rebuilder) { s.rebuilder = rebuilder }

func New(params ServiceParams, logger *zap.Logger) *Service {
	return &Service{
		routeRepo:  params.RouteRepo,
		methodRepo: params.MethodRepo,
		rebuilder:  params.Rebuilder,
		logger:     logger.Named("route-method-service"),
	}
}

func (s *Service) Get(ctx context.Context, cmd GetCommand) (*methodmodel.RouteMethod, error) {
	if err := cmd.Validate(); err != nil {
		return nil, inerrors.NewValidationError("", err)
	}

	opt, err := disambiguateIdentifier(cmd)
	if err != nil {
		return nil, err
	}

	method, err := s.methodRepo.Get(ctx, opt...)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, inerrors.NewNotFoundError("Route method not found.")
		}
		s.logger.Error("failed to get route method", zap.Error(err))
		return nil, fmt.Errorf("failed to get route method: %w", err)
	}
	return method, nil
}

func (s *Service) List(ctx context.Context, cmd ListCommand) ([]*methodmodel.RouteMethod, error) {
	if err := cmd.Validate(); err != nil {
		return nil, inerrors.NewValidationError("", err)
	}

	methods, err := s.methodRepo.List(ctx, methodrepo.WithRouteIDs(cmd.RouteID))
	if err != nil {
		s.logger.Error("failed to list route methods", zap.Error(err))
		return nil, fmt.Errorf("failed to list route methods: %w", err)
	}
	return methods, nil
}

func (s *Service) Set(ctx context.Context, cmd SetCommand) ([]*methodmodel.RouteMethod, error) {
	if err := cmd.Validate(); err != nil {
		return nil, inerrors.NewValidationError("", err)
	}

	var created []*methodmodel.RouteMethod
	err := s.methodRepo.Transaction(ctx, func(txRepo methodrepo.Repository) error {
		txRouteRepo := s.routeRepo.WithTx(txRepo)

		route, err := s.getRoute(ctx, txRouteRepo, cmd.RouteID)
		if err != nil {
			return err
		}

		if err := txRepo.Delete(ctx, methodrepo.WithRouteIDs(route.ID), methodrepo.WithForceBatch()); err != nil {
			s.logger.Error("failed to delete existing route methods", zap.String("route_id", route.ID.String()), zap.Error(err))
			return fmt.Errorf("failed to delete existing route methods: %w", err)
		}

		methods := make([]*methodmodel.RouteMethod, 0, len(cmd.Methods))
		seen := make(map[string]struct{})
		for _, spec := range cmd.Methods {
			if _, exists := seen[spec.Method]; exists {
				return inerrors.NewValidationError("Duplicated route method: " + spec.Method)
			}
			seen[spec.Method] = struct{}{}

			method := &methodmodel.RouteMethod{
				RouteID:                route.ID,
				Method:                 strings.ToUpper(spec.Method),
				MaxRequestPayloadBytes: spec.MaxRequestPayloadBytes,
				RequestTimeoutMs:       spec.RequestTimeoutMs,
				ResponseTimeoutMs:      spec.ResponseTimeoutMs,
				RateLimitPerMinute:     spec.RateLimitPerMinute,
				RequireAuthentication:  spec.RequireAuthentication,
				AllowedAuthSchemes:     datatypes.JSON(spec.AllowedAuthSchemes),
				Metadata:               datatypes.JSON(spec.Metadata),
			}
			methods = append(methods, method)
		}

		if err := txRepo.Create(ctx, methods...); err != nil {
			if errors.Is(err, database.ErrDuplicatedKey) {
				return inerrors.NewAlreadyExistsError("Route method with the same HTTP method already exists for this route.")
			}
			s.logger.Error("failed to create route methods", zap.String("route_id", route.ID.String()), zap.Error(err))
			return fmt.Errorf("failed to create route methods: %w", err)
		}

		created, err = txRepo.List(ctx, methodrepo.WithRouteIDs(route.ID))
		if err != nil {
			s.logger.Error("failed to list created route methods", zap.String("route_id", route.ID.String()), zap.Error(err))
			return fmt.Errorf("failed to list created route methods: %w", err)
		}

		if route.Enabled {
			route.Methods = created
			if err := s.rebuilder.AssembleRoute(ctx, route); err != nil {
				s.logger.Error("failed to rebuild proxy after route method changes", zap.Error(err))
				return fmt.Errorf("failed to rebuild proxy after route method changes: %w", err)
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (s *Service) Delete(ctx context.Context, cmd DeleteCommand) error {
	if err := cmd.Validate(); err != nil {
		return inerrors.NewValidationError("", err)
	}

	return s.methodRepo.Transaction(ctx, func(txRepo methodrepo.Repository) error {
		txRouteRepo := s.routeRepo.WithTx(txRepo)

		method, err := s.getMethod(ctx, txRepo, cmd.ID)
		if err != nil {
			return err
		}

		route, err := s.getRoute(ctx, txRouteRepo, method.RouteID)
		if err != nil {
			return err
		}

		if err := txRepo.Delete(ctx, methodrepo.WithIDs(method.ID)); err != nil {
			s.logger.Error("failed to delete route method", zap.String("method_id", method.ID.String()), zap.Error(err))
			return fmt.Errorf("failed to delete route method: %w", err)
		}

		if route.Enabled {
			methods, err := txRepo.List(ctx, methodrepo.WithRouteIDs(route.ID))
			if err != nil {
				s.logger.Error("failed to list remaining route methods after deletion", zap.String("route_id", route.ID.String()), zap.Error(err))
				return fmt.Errorf("failed to list remaining route methods after deletion: %w", err)
			}
			route.Methods = methods
			if err := s.rebuilder.AssembleRoute(ctx, route); err != nil {
				s.logger.Error("failed to rebuild proxy after route method deletion", zap.Error(err))
				return fmt.Errorf("failed to rebuild proxy after route method deletion: %w", err)
			}
		}
		return nil
	})
}

func (s *Service) DeleteAll(ctx context.Context, cmd DeleteAllCommand) error {
	if err := cmd.Validate(); err != nil {
		return inerrors.NewValidationError("", err)
	}

	return s.methodRepo.Transaction(ctx, func(txRepo methodrepo.Repository) error {
		txRouteRepo := s.routeRepo.WithTx(txRepo)

		route, err := s.getRoute(ctx, txRouteRepo, cmd.RouteID)
		if err != nil {
			return err
		}

		if err := txRepo.Delete(ctx, methodrepo.WithRouteIDs(route.ID), methodrepo.WithForceBatch()); err != nil {
			s.logger.Error("failed to delete all route methods", zap.String("route_id", route.ID.String()), zap.Error(err))
			return fmt.Errorf("failed to delete all route methods: %w", err)
		}

		if route.Enabled {
			route.Methods = []*methodmodel.RouteMethod{}
			if err := s.rebuilder.AssembleRoute(ctx, route); err != nil {
				s.logger.Error("failed to rebuild proxy after deleting all route methods", zap.Error(err))
				return fmt.Errorf("failed to rebuild proxy after deleting all route methods: %w", err)
			}
		}
		return nil
	})
}
