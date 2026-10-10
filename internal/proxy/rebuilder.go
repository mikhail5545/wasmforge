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

package proxy

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	routerepo "github.com/mikhail5545/wasmforge/internal/database/route"
	"github.com/mikhail5545/wasmforge/internal/database/uow"
	routemodel "github.com/mikhail5545/wasmforge/internal/models/route"
	"github.com/mikhail5545/wasmforge/internal/proxy/pipeline"
)

type Rebuilder interface {
	RebuildRoute(context.Context, uuid.UUID) error
	AssembleRoute(context.Context, *routemodel.Route) error
	DisassembleRoute(string) error
}

type rebuilder struct {
	uow     uow.UnitOfWork
	factory *PipelineFactory
	auth    pipeline.Authenticator
}

func NewRebuilder(uow uow.UnitOfWork, factory *PipelineFactory, auth pipeline.Authenticator) (Rebuilder, error) {
	if uow == nil {
		return nil, fmt.Errorf("unit of work is required")
	}
	if factory == nil {
		return nil, fmt.Errorf("pipeline factory is required")
	}
	if auth == nil {
		return nil, fmt.Errorf("authenticator is required")
	}
	return &rebuilder{
		uow:     uow,
		factory: factory,
		auth:    auth,
	}, nil
}

func (r *rebuilder) RebuildRoute(ctx context.Context, routeID uuid.UUID) error {
	route, err := r.uow.Routes().Get(ctx, routerepo.WithIDs(routeID), routerepo.WithPreloads(routerepo.PreloadMethods))
	if err != nil {
		return fmt.Errorf("failed to get route: %w", err)
	}
	return r.factory.Assemble(ctx, route, r.auth)
}

func (r *rebuilder) AssembleRoute(ctx context.Context, route *routemodel.Route) error {
	return r.factory.Assemble(ctx, route, r.auth)
}

func (r *rebuilder) DisassembleRoute(routePath string) error {
	return r.factory.Disassemble(routePath)
}
