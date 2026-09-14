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

package pipeline

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"time"

	"github.com/google/uuid"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	deploymentmodel "github.com/mikhail5545/wasmforge/internal/models/deployment"
	"github.com/mikhail5545/wasmforge/internal/runtime/core"
)

type ResolvedDeployment struct {
	Deployment deploymentmodel.Deployment
	AppType    appmodel.Type
	ProjectID  uuid.UUID
	Module     core.ModuleRef
}

type CompileSpec struct {
	Deployments   []ResolvedDeployment
	Upstream      http.Handler
	Authenticator Authenticator
	BodyLimit     int64
}

// DeploymentMetadata is the identity portion of a resolved deployment. It is
// kept on the immutable pipeline so request observers can attribute traffic to
// the exact plan that handled it.
type DeploymentMetadata struct {
	DeploymentID uuid.UUID
	AppID        uuid.UUID
	ProjectID    uuid.UUID
}

type Compiler struct {
	Runtime core.Runtime
}

func (c Compiler) Compile(ctx context.Context, spec CompileSpec) (*AtomicHandler, error) {
	plan, err := c.Build(ctx, spec)
	if err != nil {
		return nil, err
	}
	return NewAtomicHandlerFromPipeline(plan, spec.BodyLimit)
}

// Build validates and preloads a complete immutable execution plan. The plan
// can be installed into an existing AtomicHandler with Swap.
func (c Compiler) Build(ctx context.Context, spec CompileSpec) (*Pipeline, error) {
	if c.Runtime == nil {
		return nil, errors.New("compiler runtime is required")
	}
	resolved := append([]ResolvedDeployment(nil), spec.Deployments...)
	sort.SliceStable(resolved, func(i, j int) bool {
		left, right := resolved[i].Deployment, resolved[j].Deployment
		if left.ExecutionPhase != right.ExecutionPhase {
			return left.ExecutionPhase < right.ExecutionPhase
		}
		return left.Order < right.Order
	})

	plugins := make(map[core.ExecutionPhase][]Plugin)
	metadata := make([]DeploymentMetadata, 0, len(resolved))
	var terminal Terminal
	preloaded := make([]core.ModuleRef, 0, len(resolved))
	rollback := func() {
		for i := len(preloaded) - 1; i >= 0; i-- {
			_ = c.Runtime.Evict(ctx, preloaded[i])
		}
	}
	for _, item := range resolved {
		deployment := item.Deployment
		if !deployment.Enabled {
			continue
		}
		metadata = append(metadata, DeploymentMetadata{
			DeploymentID: deployment.ID,
			AppID:        deployment.AppID,
			ProjectID:    item.ProjectID,
		})
		if err := deployment.Validate(item.AppType); err != nil {
			rollback()
			return nil, fmt.Errorf("validate deployment %s: %w", deployment.ID, err)
		}
		if err := validateModuleRef(item.Module); err != nil {
			rollback()
			return nil, fmt.Errorf("deployment %s: %w", deployment.ID, err)
		}
		if err := c.Runtime.Preload(ctx, item.Module); err != nil {
			rollback()
			return nil, fmt.Errorf("preload deployment %s: %w", deployment.ID, err)
		}
		preloaded = append(preloaded, item.Module)

		if item.AppType == appmodel.TypeApp {
			if terminal != nil {
				rollback()
				return nil, errors.New("multiple enabled app terminal deployments")
			}
			terminal = AppTerminal{
				Runtime:         c.Runtime,
				Ref:             item.Module,
				Config:          append([]byte(nil), deployment.Config...),
				Limits:          invocationLimits(deployment.ExecutionLimits),
				FailurePolicy:   deployment.FailurePolicy,
				FailureResponse: deployment.FailureResponse,
				limiter:         concurrencyLimiter(deployment.ExecutionLimits),
			}
			continue
		}
		phase := core.ExecutionPhase(deployment.ExecutionPhase)
		plugins[phase] = append(plugins[phase], Plugin{
			Ref:             item.Module,
			Phase:           phase,
			Config:          append([]byte(nil), deployment.Config...),
			Limits:          invocationLimits(deployment.ExecutionLimits),
			FailurePolicy:   deployment.FailurePolicy,
			FailureResponse: deployment.FailureResponse,
			limiter:         concurrencyLimiter(deployment.ExecutionLimits),
		})
	}

	if terminal != nil && spec.Upstream != nil {
		rollback()
		return nil, errors.New("route cannot have both an upstream and an app terminal")
	}
	if terminal == nil {
		if spec.Upstream == nil {
			rollback()
			return nil, errors.New("route requires either an upstream or an app terminal")
		}
		terminal = HandlerTerminal{Handler: spec.Upstream, BodyLimit: spec.BodyLimit}
	}

	return &Pipeline{
		Runtime: c.Runtime, Authenticator: spec.Authenticator, Terminal: terminal, Plugins: plugins,
		Deployments: metadata,
	}, nil
}

func invocationLimits(l *deploymentmodel.ExecutionLimits) core.InvocationLimits {
	if l == nil {
		return core.InvocationLimits{}
	}

	limits := core.InvocationLimits{
		MaxMemoryBytes:   l.MaxMemoryBytes,
		Fuel:             l.Fuel,
		MaxRequestBytes:  l.MaxRequestBodyBytes,
		MaxResponseBytes: l.MaxResponseBodyBytes,
		MaxHostCalls:     l.MaxHostCalls,
	}
	if limitDefined(l.TimeoutMS) {
		timeout := time.Duration(*l.TimeoutMS) * time.Millisecond
		limits.Timeout = &timeout
	}
	return limits
}

func concurrencyLimiter(l *deploymentmodel.ExecutionLimits) chan struct{} {
	if l == nil {
		return nil
	}
	if limitDefined(l.MaxConcurrency) {
		return make(chan struct{}, *l.MaxConcurrency)
	}
	return nil
}

func validateModuleRef(ref core.ModuleRef) error {
	if ref.ID == nil && ref.Ref == nil {
		return errors.New("module reference must specify either id or ref")
	}
	return nil
}
