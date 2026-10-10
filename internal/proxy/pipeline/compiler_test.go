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
	"github.com/tetratelabs/wazero"
)

type compilerRuntime struct {
	invocations []core.InvocationRequest
	preloaded   []core.ModuleRef
	evicted     []core.ModuleRef
	preloadErr  map[uuid.UUID]error
}

func ptr[T any](value T) *T { return &value }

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
	id, _ := uuid.NewV7()
	deploymentID, _ := uuid.NewV7()
	appID, _ := uuid.NewV7()
	routeID, _ := uuid.NewV7()
	return ResolvedDeployment{
		AppType: kind,
		Module:  core.ModuleRef{ID: &id},
		Deployment: deploymentmodel.Deployment{
			ID: deploymentID, AppID: appID, RouteID: routeID, AppVersionConstraint: "*",
			ExecutionPhase: phase, Order: order, FailurePolicy: deploymentmodel.FailurePolicyClosed, Enabled: true,
		},
	}
}

func (*compilerRuntime) CompileModule(context.Context, []byte) (wazero.CompiledModule, error) {
	return nil, nil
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
	deployment.Deployment.ExecutionLimits = &deploymentmodel.ExecutionLimits{
		TimeoutMS: ptr(uint64(25)), MaxMemoryBytes: ptr(uint64(65536)), Fuel: ptr(uint64(12)), MaxRequestBodyBytes: ptr(uint64(10)),
		MaxResponseBodyBytes: ptr(uint64(20)), MaxHostCalls: ptr(uint64(3)), MaxConcurrency: ptr(uint32(2)),
	}
	plan, err := (Compiler{Runtime: runtime}).Build(context.Background(), CompileSpec{
		Deployments: []ResolvedDeployment{deployment},
		Upstream:    http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}),
	})
	require.NoError(t, err)
	plugin := plan.Plugins[core.ExecutionPhaseBeforeUpstream][0]
	assert.Equal(t, 25*time.Millisecond, *plugin.Limits.Timeout)
	assert.Equal(t, uint64(65536), *plugin.Limits.MaxMemoryBytes)
	assert.Equal(t, uint64(12), *plugin.Limits.Fuel)
	assert.Equal(t, uint64(10), *plugin.Limits.MaxRequestBytes)
	assert.Equal(t, uint64(20), *plugin.Limits.MaxResponseBytes)
	assert.Equal(t, uint64(3), *plugin.Limits.MaxHostCalls)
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
	handler, err := NewAtomicHandlerFromPipeline(oldPlan, 1024)
	require.NoError(t, err)

	newPlan, err := compiler.Build(context.Background(), CompileSpec{Upstream: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("new"))
	})})
	require.NoError(t, err)
	require.NoError(t, handler.SwapPipeline(newPlan, 1024))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
	assert.Equal(t, "new", recorder.Body.String())
}
