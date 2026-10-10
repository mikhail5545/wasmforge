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

package deployment

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database/uow"
	"github.com/mikhail5545/wasmforge/internal/proxy"
	"github.com/mikhail5545/wasmforge/internal/proxy/pipeline"
	"github.com/mikhail5545/wasmforge/internal/runtime/core"
	"go.uber.org/zap"
)

type Service struct {
	uow        uow.UnitOfWork
	transactor uow.Transactor
	compiler   pipeline.Compiler
	rebuilder  proxy.Rebuilder
	logger     *zap.Logger
}

type ServiceParams struct {
	Runtime    core.Runtime
	Uow        uow.UnitOfWork
	Transactor uow.Transactor
}

func (s *Service) SetRebuilder(rebuilder proxy.Rebuilder) {
	s.rebuilder = rebuilder
}

func New(params ServiceParams, logger *zap.Logger) (*Service, error) {
	if params.Runtime == nil {
		return nil, fmt.Errorf("runtime is required")
	}
	if params.Uow == nil {
		return nil, fmt.Errorf("unit of work is required")
	}
	if params.Transactor == nil {
		return nil, fmt.Errorf("transactor is required")
	}
	return &Service{
		uow:        params.Uow,
		transactor: params.Transactor,
		compiler:   pipeline.Compiler{Runtime: params.Runtime},
		logger:     logger.Named("deployment-service"),
	}, nil
}

type BuildParams struct {
	RouteID       uuid.UUID
	Upstream      http.Handler
	Authenticator pipeline.Authenticator
	BodyLimit     int64
}

func (s *Service) BuildPlan(ctx context.Context, params BuildParams) (*pipeline.Pipeline, error) {
	items, err := s.listResolvedByRoute(ctx, params.RouteID)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("no deployments found for route %s", params.RouteID)
	}
	resolved := make([]pipeline.ResolvedDeployment, 0, len(items))
	for _, item := range items {
		resolved = append(resolved, pipeline.ResolvedDeployment{
			Deployment: *item.Deployment,
			AppType:    item.App.Type,
			ProjectID:  item.App.ProjectID,
			Module:     core.ModuleRef{ID: &item.ArtifactObject.ID},
		})
	}
	return s.compiler.Build(ctx, pipeline.CompileSpec{
		Deployments: resolved, Upstream: params.Upstream,
		Authenticator: params.Authenticator, BodyLimit: params.BodyLimit,
	})
}

func (s *Service) CompileRoutePlan(
	ctx context.Context,
	routeID uuid.UUID,
	upstream http.Handler,
	authenticator pipeline.Authenticator,
	bodyLimit int64,
) (*pipeline.Pipeline, error) {
	return s.BuildPlan(ctx, BuildParams{
		RouteID:       routeID,
		Upstream:      upstream,
		Authenticator: authenticator,
		BodyLimit:     bodyLimit,
	})
}
