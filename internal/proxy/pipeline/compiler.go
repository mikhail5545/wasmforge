package pipeline

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"time"

	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	deploymentmodel "github.com/mikhail5545/wasmforge/internal/models/deployment"
	"github.com/mikhail5545/wasmforge/internal/runtime/core"
)

type ResolvedDeployment struct {
	Deployment deploymentmodel.Deployment
	AppType    appmodel.Type
	Module     core.ModuleRef
}

type CompileSpec struct {
	Deployments   []ResolvedDeployment
	Upstream      http.Handler
	Authenticator Authenticator
	BodyLimit     int64
}

type Compiler struct {
	Runtime core.Runtime
}

func (c Compiler) Compile(ctx context.Context, spec CompileSpec) (*AtomicHTTPHandler, error) {
	plan, err := c.Build(ctx, spec)
	if err != nil {
		return nil, err
	}
	return NewAtomicHTTPHandler(plan, spec.BodyLimit)
}

// Build validates and preloads a complete immutable execution plan. The plan
// can be installed into an existing AtomicHTTPHandler with Swap.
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
		if err := deployment.ValidateFor(item.AppType); err != nil {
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
				Runtime: c.Runtime, Ref: item.Module, Config: append([]byte(nil), deployment.Config...),
				Limits: invocationLimits(deployment.Limits), FailurePolicy: deployment.FailurePolicy,
				FailureResponse: deployment.FailureResponse, limiter: concurrencyLimiter(deployment.Limits.MaxConcurrency),
			}
			continue
		}
		phase := core.ExecutionPhase(deployment.ExecutionPhase)
		plugins[phase] = append(plugins[phase], Plugin{
			Ref: item.Module, Phase: phase, Config: append([]byte(nil), deployment.Config...),
			Limits: invocationLimits(deployment.Limits), FailurePolicy: deployment.FailurePolicy,
			FailureResponse: deployment.FailureResponse, limiter: concurrencyLimiter(deployment.Limits.MaxConcurrency),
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
	}, nil
}

func invocationLimits(l deploymentmodel.ExecutionLimits) core.InvocationLimits {
	return core.InvocationLimits{
		Timeout:        time.Duration(l.TimeoutMS) * time.Millisecond,
		MaxMemoryBytes: l.MaxMemoryBytes, Fuel: l.Fuel,
		MaxRequestBytes: l.MaxRequestBodyBytes, MaxResponseBytes: l.MaxResponseBodyBytes,
		MaxHostCalls: l.MaxHostCalls,
	}
}

func concurrencyLimiter(max uint32) chan struct{} {
	if max == 0 {
		return nil
	}
	return make(chan struct{}, max)
}

func validateModuleRef(ref core.ModuleRef) error {
	count := 0
	if ref.ID != nil {
		count++
	}
	if ref.Ref != nil {
		count++
	}
	if ref.ProjectID != nil || ref.Name != nil || ref.Version != nil {
		if ref.ProjectID == nil || ref.Name == nil || ref.Version == nil {
			return errors.New("module name reference requires project_id, name, and version")
		}
		count++
	}
	if count != 1 {
		return errors.New("module reference must specify exactly one identifier")
	}
	return nil
}
