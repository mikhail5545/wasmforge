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

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	routerepo "github.com/mikhail5545/wasmforge/internal/database/route"
	methodrepo "github.com/mikhail5545/wasmforge/internal/database/route/method"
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

func (s *Service) createMethods(ctx context.Context, txRepo methodrepo.Repository, routeID uuid.UUID, cmd CreateCommand) error {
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
	if err := txRepo.Create(ctx, methods...); err != nil {
		if errors.Is(err, database.ErrDuplicatedKey) {
			return inerrors.NewAlreadyExistsError("Route method with the same http method already exists for this route.")
		}
		s.logger.Error("failed to create route methods", zap.String("route_id", routeID.String()), zap.Error(err))
		return fmt.Errorf("failed to create route methods: %w", err)
	}
	return nil
}

func (s *Service) getRoute(ctx context.Context, txRepo routerepo.Repository, id uuid.UUID) (*routemodel.Route, error) {
	route, err := txRepo.Get(ctx, routerepo.WithIDs(id))
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			return nil, inerrors.NewNotFoundError("Route not found.")
		}
		s.logger.Error("failed to lock route", zap.String("route_id", id.String()), zap.Error(err))
		return nil, fmt.Errorf("failed to lock route: %w", err)
	}
	return route, nil
}

func (s *Service) refetchRoute(ctx context.Context, txRepo routerepo.Repository, id uuid.UUID) (*routemodel.Route, error) {
	route, err := txRepo.Get(ctx, routerepo.WithIDs(id), routerepo.WithPreloads(routerepo.PreloadMethods))
	if err != nil {
		s.logger.Error("failed to refetch route", zap.String("route_id", id.String()), zap.Error(err))
		return nil, fmt.Errorf("failed to refetch route: %w", err)
	}
	return route, nil
}

func applyPatch(route *routemodel.Route, cmd UpdateCommand) (*routemodel.Route, []string, error) {
	fields := make([]string, 0)
	candidate := *route

	if cmd.Path.Set {
		if cmd.Path.Value == nil {
			return nil, nil, fmt.Errorf("path cannot be set to nil")
		}
		candidate.Path = *cmd.Path.Value
		fields = append(fields, "path")
	}
	if cmd.TargetURL.Set {
		if cmd.TargetURL.Value == nil {
			return nil, nil, fmt.Errorf("target_url cannot be set to nil")
		}
		candidate.TargetURL = *cmd.TargetURL.Value
		fields = append(fields, "target_url")
	}
	if cmd.IdleConnTimeout.Set {
		if cmd.IdleConnTimeout.Value == nil {
			return nil, nil, fmt.Errorf("idle_conn_timeout cannot be set to nil")
		}
		candidate.IdleConnTimeout = *cmd.IdleConnTimeout.Value
		fields = append(fields, "idle_conn_timeout")
	}
	if cmd.TLSHandshakeTimeout.Set {
		if cmd.TLSHandshakeTimeout.Value == nil {
			return nil, nil, fmt.Errorf("tls_handshake_timeout cannot be set to nil")
		}
		candidate.TLSHandshakeTimeout = *cmd.TLSHandshakeTimeout.Value
		fields = append(fields, "tls_handshake_timeout")
	}
	if cmd.ExpectContinueTimeout.Set {
		if cmd.ExpectContinueTimeout.Value == nil {
			return nil, nil, fmt.Errorf("expect_continue_timeout cannot be set to nil")
		}
		candidate.ExpectContinueTimeout = *cmd.ExpectContinueTimeout.Value
		fields = append(fields, "expect_continue_timeout")
	}
	if cmd.MaxIdleCons.Set {
		candidate.MaxIdleCons = cmd.MaxIdleCons.Value
		fields = append(fields, "max_idle_cons")
	}
	if cmd.MaxIdleConsPerHost.Set {
		candidate.MaxIdleConsPerHost = cmd.MaxIdleConsPerHost.Value
		fields = append(fields, "max_idle_cons_per_host")
	}
	if cmd.MaxConsPerHost.Set {
		candidate.MaxConsPerHost = cmd.MaxConsPerHost.Value
		fields = append(fields, "max_cons_per_host")
	}
	if cmd.ResponseHeaderTimeout.Set {
		candidate.ResponseHeaderTimeout = cmd.ResponseHeaderTimeout.Value
		fields = append(fields, "response_header_timeout")
	}

	return &candidate, fields, nil
}

func extractIdentifier(req *routemodel.GetRequest) (opt routerepo.FilterOption, err error) {
	if err := req.Validate(); err != nil {
		return nil, inerrors.NewValidationErrorUndetailed(err)
	}
	switch {
	case req.ID != nil:
		id, err := uuid.Parse(*req.ID)
		if err != nil {
			return nil, inerrors.NewInvalidArgumentErrorUndetailed(err)
		}
		return routerepo.WithIDs(id), nil
	case req.Path != nil:
		return routerepo.WithPaths(*req.Path), nil
	default:
		return nil, inerrors.NewInvalidArgumentErrorUndetailed("either id or path must be provided")
	}
}
