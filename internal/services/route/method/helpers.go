/*
 * Copyright (c) 2026. Mikhail Kulik.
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

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	routerepo "github.com/mikhail5545/wasmforge/internal/database/route"
	methodrepo "github.com/mikhail5545/wasmforge/internal/database/route/method"
	"github.com/mikhail5545/wasmforge/internal/database/uow"
	serviceerrors "github.com/mikhail5545/wasmforge/internal/errors"
	routemodel "github.com/mikhail5545/wasmforge/internal/models/route"
	methodmodel "github.com/mikhail5545/wasmforge/internal/models/route/method"
	"go.uber.org/zap"
)

func disambiguateIdentifier(cmd GetCommand) ([]methodrepo.FilterOption, error) {
	if cmd.ID != nil {
		return []methodrepo.FilterOption{methodrepo.WithIDs(*cmd.ID)}, nil
	}
	if cmd.RouteID != nil && cmd.Method != nil {
		return []methodrepo.FilterOption{methodrepo.WithRouteIDs(*cmd.RouteID), methodrepo.WithMethods(*cmd.Method)}, nil
	}
	return nil, serviceerrors.NewInvalidArgumentError("Either ID or both RouteID and Method must be provided.")
}

func (s *Service) getRoute(ctx context.Context, txUow uow.UnitOfWork, id uuid.UUID) (*routemodel.Route, error) {
	route, err := txUow.Routes().Get(ctx, routerepo.WithIDs(id))
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, serviceerrors.NewNotFoundError("Route not found.")
		}
		s.logger.Error("failed to get route", zap.Error(err))
		return nil, fmt.Errorf("failed to get route: %w", err)
	}
	return route, nil
}

func (s *Service) getMethod(ctx context.Context, txUow uow.UnitOfWork, id uuid.UUID) (*methodmodel.RouteMethod, error) {
	method, err := txUow.RouteMethods().Get(ctx, methodrepo.WithIDs(id))
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, serviceerrors.NewNotFoundError("Route method not found.")
		}
		s.logger.Error("failed to get route method", zap.Error(err))
		return nil, fmt.Errorf("failed to get route method: %w", err)
	}
	return method, nil
}
