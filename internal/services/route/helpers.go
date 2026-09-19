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
	"reflect"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	routerepo "github.com/mikhail5545/wasmforge/internal/database/route"
	"github.com/mikhail5545/wasmforge/internal/database/uow"
	inerrors "github.com/mikhail5545/wasmforge/internal/errors"
	routemodel "github.com/mikhail5545/wasmforge/internal/models/route"
	methodmodel "github.com/mikhail5545/wasmforge/internal/models/route/method"
	"go.uber.org/zap"
	"gorm.io/datatypes"
)

func disambiguateIdentifier(cmd GetCommand) (routerepo.FilterOption, error) {
	if cmd.ID != nil {
		return routerepo.WithIDs(*cmd.ID), nil
	}
	if cmd.Path != nil {
		return routerepo.WithPaths(*cmd.Path), nil
	}
	return nil, inerrors.NewInvalidArgumentError("Either ID or Path must be provided.")
}

func (s *Service) createMethods(ctx context.Context, txUow uow.UnitOfWork, routeID uuid.UUID, cmd CreateCommand) error {
	if len(cmd.Methods) == 0 {
		return nil
	}

	seen := make(map[string]struct{})
	methods := make([]*methodmodel.RouteMethod, 0, len(cmd.Methods))
	for _, spec := range cmd.Methods {
		if _, exists := seen[spec.Method]; exists {
			return inerrors.NewValidationError("Duplicated route method: " + spec.Method)
		}
		seen[spec.Method] = struct{}{}

		method := &methodmodel.RouteMethod{
			RouteID:                routeID,
			Method:                 spec.Method,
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
	if err := txUow.RouteMethods().Create(ctx, methods...); err != nil {
		if errors.Is(err, database.ErrDuplicatedKey) {
			return inerrors.NewAlreadyExistsError("Route method with the same http method already exists for this route.")
		}
		s.logger.Error("failed to create route methods", zap.String("route_id", routeID.String()), zap.Error(err))
		return fmt.Errorf("failed to create route methods: %w", err)
	}
	return nil
}

func (s *Service) getRoute(ctx context.Context, txUow uow.UnitOfWork, id uuid.UUID) (*routemodel.Route, error) {
	route, err := txUow.Routes().Get(ctx, routerepo.WithIDs(id))
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, inerrors.NewNotFoundError("Route not found.")
		}
		s.logger.Error("failed to lock route", zap.String("route_id", id.String()), zap.Error(err))
		return nil, fmt.Errorf("failed to lock route: %w", err)
	}
	return route, nil
}

func (s *Service) refetchRoute(ctx context.Context, txUow uow.UnitOfWork, id uuid.UUID) (*routemodel.Route, error) {
	route, err := txUow.Routes().Get(ctx, routerepo.WithIDs(id), routerepo.WithPreloads(routerepo.PreloadMethods))
	if err != nil {
		s.logger.Error("failed to refetch route", zap.String("route_id", id.String()), zap.Error(err))
		return nil, fmt.Errorf("failed to refetch route: %w", err)
	}
	return route, nil
}

func applyPatch(route *routemodel.Route, cmd UpdateCommand) (*routemodel.Route, []string, error) {
	candidate := *route

	if cmd.Path.Set {
		if cmd.Path.Value == nil {
			return nil, nil, fmt.Errorf("path cannot be set to nil")
		}
		candidate.Path = *cmd.Path.Value
	}
	if cmd.TargetURL.Set {
		if cmd.TargetURL.Value == nil {
			return nil, nil, fmt.Errorf("target_url cannot be set to nil")
		}
		candidate.TargetURL = *cmd.TargetURL.Value
	}
	if cmd.IdleConnTimeout.Set {
		if cmd.IdleConnTimeout.Value == nil {
			return nil, nil, fmt.Errorf("idle_conn_timeout cannot be set to nil")
		}
		candidate.IdleConnTimeout = *cmd.IdleConnTimeout.Value
	}
	if cmd.TLSHandshakeTimeout.Set {
		if cmd.TLSHandshakeTimeout.Value == nil {
			return nil, nil, fmt.Errorf("tls_handshake_timeout cannot be set to nil")
		}
		candidate.TLSHandshakeTimeout = *cmd.TLSHandshakeTimeout.Value
	}
	if cmd.ExpectContinueTimeout.Set {
		if cmd.ExpectContinueTimeout.Value == nil {
			return nil, nil, fmt.Errorf("expect_continue_timeout cannot be set to nil")
		}
		candidate.ExpectContinueTimeout = *cmd.ExpectContinueTimeout.Value
	}
	if cmd.MaxIdleCons.Set {
		candidate.MaxIdleCons = cmd.MaxIdleCons.Value
	}
	if cmd.MaxIdleConsPerHost.Set {
		candidate.MaxIdleConsPerHost = cmd.MaxIdleConsPerHost.Value
	}
	if cmd.MaxConsPerHost.Set {
		candidate.MaxConsPerHost = cmd.MaxConsPerHost.Value
	}
	if cmd.ResponseHeaderTimeout.Set {
		candidate.ResponseHeaderTimeout = cmd.ResponseHeaderTimeout.Value
	}

	return &candidate, diffRoutes(route, &candidate), nil
}

func diffRoutes(before, after *routemodel.Route) []string {
	var fields []string
	if before.Path != after.Path {
		fields = append(fields, "path")
	}
	if before.TargetURL != after.TargetURL {
		fields = append(fields, "target_url")
	}
	if before.IdleConnTimeout != after.IdleConnTimeout {
		fields = append(fields, "idle_conn_timeout")
	}
	if before.TLSHandshakeTimeout != after.TLSHandshakeTimeout {
		fields = append(fields, "tls_handshake_timeout")
	}
	if before.ExpectContinueTimeout != after.ExpectContinueTimeout {
		fields = append(fields, "expect_continue_timeout")
	}
	if !reflect.DeepEqual(before.MaxIdleCons, after.MaxIdleCons) {
		fields = append(fields, "max_idle_cons")
	}
	if !reflect.DeepEqual(before.MaxIdleConsPerHost, after.MaxIdleConsPerHost) {
		fields = append(fields, "max_idle_cons_per_host")
	}
	if !reflect.DeepEqual(before.MaxConsPerHost, after.MaxConsPerHost) {
		fields = append(fields, "max_cons_per_host")
	}
	if !reflect.DeepEqual(before.ResponseHeaderTimeout, after.ResponseHeaderTimeout) {
		fields = append(fields, "response_header_timeout")
	}
	return fields
}
