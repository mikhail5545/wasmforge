package pipeline

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	deploymentmodel "github.com/mikhail5545/wasmforge/internal/models/deployment"
	"github.com/mikhail5545/wasmforge/internal/runtime/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type compilerRuntime struct {
	invocations []core.InvocationRequest
	preloaded   []core.ModuleRef
	evicted     []core.ModuleRef
	preloadErr  map[uuid.UUID]error
}

func (r *compilerRuntime) Invoke(_ context.Context, req core.InvocationRequest) (core.InvocationResult, error) {
	r.invocations = append(r.invocations, req)
	if req.ExecutionMode == core.ExecutionModeApp {
		status := http.StatusCreated
		body := []byte("app")
		return core.InvocationResult{Outcome: core.OutcomeRespond, ResponsePatch: &core.ResponsePatch{StatusCode: &status, Body: &body}}, nil
	}
	return core.InvocationResult{Outcome: core.OutcomeContinue}, nil
}
func (r *compilerRuntime) Preload(_ context.Context, ref core.ModuleRef) error {
	if ref.ID != nil && r.preloadErr != nil && r.preloadErr[*ref.ID] != nil {
		return r.preloadErr[*ref.ID]
	}
	r.preloaded = append(r.preloaded, ref)
	return nil
}
func (r *compilerRuntime) Evict(_ context.Context, ref core.ModuleRef) error {
	r.evicted = append(r.evicted, ref)
	return nil
}
func (*compilerRuntime) Close(context.Context) error { return nil }

func resolvedDeployment(kind appmodel.Type, phase deploymentmodel.ExecutionPhase, order int) ResolvedDeployment {
	id := uuid.New()
	return ResolvedDeployment{
		AppType: kind,
		Module:  core.ModuleRef{ID: &id},
		Deployment: deploymentmodel.Deployment{
			ID: uuid.New(), AppID: uuid.New(), RouteID: uuid.New(), AppVersionConstraint: "*",
			ExecutionPhase: phase, Order: order, FailurePolicy: deploymentmodel.FailurePolicyClosed, Enabled: true,
		},
	}
}

func TestCompilerBuildsOrderedPluginPlanWithUpstream(t *testing.T) {
	runtime := &compilerRuntime{}
	second := resolvedDeployment(appmodel.TypePlugin, deploymentmodel.ExecutionPhaseBeforeUpstream, 2)
	first := resolvedDeployment(appmodel.TypePlugin, deploymentmodel.ExecutionPhaseBeforeUpstream, 1)
	compiler := Compiler{Runtime: runtime}
	handler, err := compiler.Compile(context.Background(), CompileSpec{
		Deployments: []ResolvedDeployment{second, first},
		Upstream: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}),
	})
	require.NoError(t, err)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
	assert.Equal(t, http.StatusNoContent, recorder.Code)
	require.Len(t, runtime.invocations, 2)
	assert.Equal(t, *first.Module.ID, *runtime.invocations[0].Ref.ID)
	assert.Equal(t, *second.Module.ID, *runtime.invocations[1].Ref.ID)
}

func TestCompilerCarriesDeploymentLimits(t *testing.T) {
	runtime := &compilerRuntime{}
	deployment := resolvedDeployment(appmodel.TypePlugin, deploymentmodel.ExecutionPhaseBeforeUpstream, 1)
	deployment.Deployment.Limits = deploymentmodel.ExecutionLimits{
		TimeoutMS: 25, MaxMemoryBytes: 65536, Fuel: 12, MaxRequestBodyBytes: 10,
		MaxResponseBodyBytes: 20, MaxHostCalls: 3, MaxConcurrency: 2,
	}
	plan, err := (Compiler{Runtime: runtime}).Build(context.Background(), CompileSpec{
		Deployments: []ResolvedDeployment{deployment},
		Upstream:    http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}),
	})
	require.NoError(t, err)
	plugin := plan.Plugins[core.ExecutionPhaseBeforeUpstream][0]
	assert.Equal(t, 25*time.Millisecond, plugin.Limits.Timeout)
	assert.Equal(t, uint64(65536), plugin.Limits.MaxMemoryBytes)
	assert.Equal(t, uint64(12), plugin.Limits.Fuel)
	assert.Equal(t, uint64(10), plugin.Limits.MaxRequestBytes)
	assert.Equal(t, uint64(20), plugin.Limits.MaxResponseBytes)
	assert.Equal(t, uint64(3), plugin.Limits.MaxHostCalls)
	assert.Equal(t, 2, cap(plugin.limiter))
}

func TestCompilerBuildsNativeAppTerminal(t *testing.T) {
	runtime := &compilerRuntime{}
	app := resolvedDeployment(appmodel.TypeApp, deploymentmodel.ExecutionPhaseTerminal, 0)
	handler, err := (Compiler{Runtime: runtime}).Compile(context.Background(), CompileSpec{Deployments: []ResolvedDeployment{app}})
	require.NoError(t, err)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
	assert.Equal(t, http.StatusCreated, recorder.Code)
	assert.Equal(t, "app", recorder.Body.String())
	require.Len(t, runtime.invocations, 1)
	assert.Equal(t, core.ExecutionModeApp, runtime.invocations[0].ExecutionMode)
}

func TestCompilerRejectsUpstreamAndAppCombination(t *testing.T) {
	runtime := &compilerRuntime{}
	app := resolvedDeployment(appmodel.TypeApp, deploymentmodel.ExecutionPhaseTerminal, 0)
	_, err := (Compiler{Runtime: runtime}).Compile(context.Background(), CompileSpec{
		Deployments: []ResolvedDeployment{app}, Upstream: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}),
	})
	require.ErrorContains(t, err, "both an upstream and an app")
	assert.Len(t, runtime.evicted, 1)
}

func TestCompilerRollsBackPreloadsOnFailure(t *testing.T) {
	first := resolvedDeployment(appmodel.TypePlugin, deploymentmodel.ExecutionPhaseBeforeAuth, 1)
	second := resolvedDeployment(appmodel.TypePlugin, deploymentmodel.ExecutionPhaseBeforeAuth, 2)
	runtime := &compilerRuntime{preloadErr: map[uuid.UUID]error{*second.Module.ID: errors.New("compile failed")}}
	_, err := (Compiler{Runtime: runtime}).Compile(context.Background(), CompileSpec{
		Deployments: []ResolvedDeployment{first, second}, Upstream: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}),
	})
	require.ErrorContains(t, err, "preload deployment")
	require.Len(t, runtime.evicted, 1)
	assert.Equal(t, *first.Module.ID, *runtime.evicted[0].ID)
}

func TestCompilerBuildCanReplaceExistingAtomicHandler(t *testing.T) {
	runtime := &compilerRuntime{}
	compiler := Compiler{Runtime: runtime}
	oldPlan, err := compiler.Build(context.Background(), CompileSpec{Upstream: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("old"))
	})})
	require.NoError(t, err)
	handler, err := NewAtomicHTTPHandler(oldPlan, 1024)
	require.NoError(t, err)

	newPlan, err := compiler.Build(context.Background(), CompileSpec{Upstream: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("new"))
	})})
	require.NoError(t, err)
	require.NoError(t, handler.Swap(newPlan, 1024))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
	assert.Equal(t, "new", recorder.Body.String())
}
