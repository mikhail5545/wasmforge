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
	"testing"

	"github.com/google/uuid"
	deploymentmodel "github.com/mikhail5545/wasmforge/internal/models/deployment"
	"github.com/mikhail5545/wasmforge/internal/runtime/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tetratelabs/wazero"
	"gorm.io/datatypes"
)

type runtimeStub struct {
	invoke func(core.InvocationRequest) (core.InvocationResult, error)
}

func (r runtimeStub) Invoke(_ context.Context, req core.InvocationRequest) (core.InvocationResult, error) {
	return r.invoke(req)
}
func (runtimeStub) Preload(context.Context, core.ModuleRef) error { return nil }
func (runtimeStub) Evict(context.Context, core.ModuleRef) error   { return nil }
func (runtimeStub) Close(context.Context) error                   { return nil }
func (runtimeStub) CompileModule(context.Context, []byte) (wazero.CompiledModule, error) {
	return nil, nil
}

type terminalFunc func(context.Context, *Exchange) error

func (f terminalFunc) Execute(ctx context.Context, exchange *Exchange) error { return f(ctx, exchange) }

func pluginWithID(id uuid.UUID, phase core.ExecutionPhase) Plugin {
	return Plugin{Ref: core.ModuleRef{ID: &id}, Phase: phase}
}

func TestPipelineExecutesPhasesAndUnwindsAfterUpstream(t *testing.T) {
	ids := []uuid.UUID{uuid.New(), uuid.New(), uuid.New(), uuid.New()}
	var calls []uuid.UUID
	runtime := runtimeStub{invoke: func(req core.InvocationRequest) (core.InvocationResult, error) {
		calls = append(calls, *req.Ref.ID)
		return core.InvocationResult{Outcome: core.OutcomeContinue}, nil
	}}
	p := Pipeline{
		Runtime: runtime,
		Terminal: terminalFunc(func(_ context.Context, exchange *Exchange) error {
			calls = append(calls, uuid.Nil)
			exchange.Response = &Response{StatusCode: http.StatusCreated, Header: make(http.Header)}
			return nil
		}),
		Plugins: map[core.ExecutionPhase][]Plugin{
			core.ExecutionPhaseBeforeAuth:     {pluginWithID(ids[0], core.ExecutionPhaseBeforeAuth)},
			core.ExecutionPhaseBeforeUpstream: {pluginWithID(ids[1], core.ExecutionPhaseBeforeUpstream)},
			core.ExecutionPhaseAfterUpstream:  {pluginWithID(ids[2], core.ExecutionPhaseAfterUpstream), pluginWithID(ids[3], core.ExecutionPhaseAfterUpstream)},
		},
	}

	exchange := &Exchange{Request: core.RequestContext{Header: make(http.Header)}}
	require.NoError(t, p.Execute(context.Background(), exchange))
	assert.Equal(t, []uuid.UUID{ids[0], ids[1], uuid.Nil, ids[3], ids[2]}, calls)
	assert.Equal(t, http.StatusCreated, exchange.Response.StatusCode)
}

func TestPipelineShortCircuitsWithPatchedResponse(t *testing.T) {
	body := []byte("blocked")
	status := http.StatusTeapot
	runtime := runtimeStub{invoke: func(core.InvocationRequest) (core.InvocationResult, error) {
		return core.InvocationResult{Outcome: core.OutcomeReject, ResponsePatch: &core.ResponsePatch{
			StatusCode: &status, Body: &body,
		}}, nil
	}}
	terminalCalled := false
	p := Pipeline{
		Runtime:  runtime,
		Terminal: terminalFunc(func(context.Context, *Exchange) error { terminalCalled = true; return nil }),
		Plugins:  map[core.ExecutionPhase][]Plugin{core.ExecutionPhaseBeforeAuth: {{}}},
	}

	exchange := &Exchange{Request: core.RequestContext{Header: make(http.Header)}}
	require.NoError(t, p.Execute(context.Background(), exchange))
	assert.False(t, terminalCalled)
	assert.Equal(t, status, exchange.Response.StatusCode)
	assert.Equal(t, body, exchange.Response.Body)
}

func TestPipelineOnErrorCanRecover(t *testing.T) {
	onErrorCalls := 0
	runtime := runtimeStub{invoke: func(req core.InvocationRequest) (core.InvocationResult, error) {
		require.Equal(t, core.ExecutionPhaseOnError, req.ExecutionPhase)
		onErrorCalls++
		status := http.StatusBadGateway
		return core.InvocationResult{Outcome: core.OutcomeRespond, ResponsePatch: &core.ResponsePatch{StatusCode: &status}}, nil
	}}
	p := Pipeline{
		Runtime:  runtime,
		Terminal: terminalFunc(func(context.Context, *Exchange) error { return errors.New("upstream unavailable") }),
		Plugins:  map[core.ExecutionPhase][]Plugin{core.ExecutionPhaseOnError: {{}}},
	}

	exchange := &Exchange{Request: core.RequestContext{Header: make(http.Header)}}
	require.NoError(t, p.Execute(context.Background(), exchange))
	assert.Equal(t, 1, onErrorCalls)
	assert.Equal(t, http.StatusBadGateway, exchange.Response.StatusCode)
	assert.ErrorContains(t, exchange.Err, "upstream unavailable")
}

func TestPipelineAppliesExplicitEmptyBodyAndHeaderOperations(t *testing.T) {
	emptyBody := []byte{}
	runtime := runtimeStub{invoke: func(core.InvocationRequest) (core.InvocationResult, error) {
		return core.InvocationResult{Outcome: core.OutcomeContinue, RequestPatch: &core.RequestPatch{
			Body:    &emptyBody,
			Headers: core.HeaderPatch{Remove: []string{"X-Remove"}, Set: map[string][]string{"X-Set": {"new"}}, Add: map[string][]string{"X-Add": {"two"}}},
		}}, nil
	}}
	p := Pipeline{
		Runtime:  runtime,
		Terminal: terminalFunc(func(context.Context, *Exchange) error { return nil }),
		Plugins:  map[core.ExecutionPhase][]Plugin{core.ExecutionPhaseBeforeUpstream: {{}}},
	}
	exchange := &Exchange{Request: core.RequestContext{Body: []byte("old"), Header: http.Header{
		"X-Remove": {"value"}, "X-Set": {"old"}, "X-Add": {"one"},
	}}}

	require.NoError(t, p.Execute(context.Background(), exchange))
	assert.Empty(t, exchange.Request.Body)
	assert.NotContains(t, exchange.Request.Header, "X-Remove")
	assert.Equal(t, []string{"new"}, exchange.Request.Header["X-Set"])
	assert.Equal(t, []string{"one", "two"}, exchange.Request.Header["X-Add"])
}

func TestAfterUpstreamInvocationReceivesResponseAndConfiguration(t *testing.T) {
	config := []byte(`{"mode":"audit"}`)
	runtime := runtimeStub{invoke: func(req core.InvocationRequest) (core.InvocationResult, error) {
		require.Equal(t, config, []byte(req.Config))
		require.NotNil(t, req.Context.Response)
		assert.Equal(t, http.StatusAccepted, req.Context.Response.StatusCode)
		assert.Equal(t, "upstream", string(req.Context.Response.Body))
		return core.InvocationResult{Outcome: core.OutcomeContinue}, nil
	}}
	p := Pipeline{
		Runtime: runtime,
		Terminal: terminalFunc(func(_ context.Context, exchange *Exchange) error {
			exchange.Response = &Response{StatusCode: http.StatusAccepted, Header: make(http.Header), Body: []byte("upstream")}
			return nil
		}),
		Plugins: map[core.ExecutionPhase][]Plugin{
			core.ExecutionPhaseAfterUpstream: {{Config: config}},
		},
	}

	exchange := &Exchange{Request: core.RequestContext{Header: make(http.Header)}}
	require.NoError(t, p.Execute(context.Background(), exchange))
}

func TestDeploymentFailurePolicies(t *testing.T) {
	for _, tc := range []struct {
		name         string
		policy       deploymentmodel.FailurePolicy
		wantErr      bool
		wantStatus   int
		wantTerminal bool
	}{
		{name: "closed", policy: deploymentmodel.FailurePolicyClosed, wantErr: true},
		{name: "open", policy: deploymentmodel.FailurePolicyOpen, wantTerminal: true},
		{name: "continue", policy: deploymentmodel.FailurePolicyContinuePipeline, wantTerminal: true},
		{name: "response", policy: deploymentmodel.FailurePolicyReturnResponse, wantStatus: http.StatusServiceUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			terminalCalled := false
			p := Pipeline{
				Runtime: runtimeStub{invoke: func(core.InvocationRequest) (core.InvocationResult, error) {
					return core.InvocationResult{}, errors.New("limit reached")
				}},
				Terminal: terminalFunc(func(_ context.Context, exchange *Exchange) error {
					terminalCalled = true
					exchange.Response = &Response{StatusCode: http.StatusOK, Header: make(http.Header)}
					return nil
				}),
				Plugins: map[core.ExecutionPhase][]Plugin{core.ExecutionPhaseBeforeUpstream: {{
					FailurePolicy:   tc.policy,
					FailureResponse: &deploymentmodel.FailureResponse{StatusCode: http.StatusServiceUnavailable, Body: datatypes.JSON("unavailable")},
				}}},
			}
			exchange := &Exchange{Request: core.RequestContext{Header: make(http.Header)}}
			err := p.Execute(context.Background(), exchange)
			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.wantTerminal, terminalCalled)
			if tc.wantStatus != 0 {
				require.NotNil(t, exchange.Response)
				assert.Equal(t, tc.wantStatus, exchange.Response.StatusCode)
				assert.Equal(t, "unavailable", string(exchange.Response.Body))
			}
		})
	}
}

func TestDeploymentRequestBodyLimitSkipsOpenPlugin(t *testing.T) {
	invoked := false
	p := Pipeline{
		Runtime: runtimeStub{invoke: func(core.InvocationRequest) (core.InvocationResult, error) {
			invoked = true
			return core.InvocationResult{Outcome: core.OutcomeContinue}, nil
		}},
		Terminal: terminalFunc(func(_ context.Context, exchange *Exchange) error {
			exchange.Response = &Response{StatusCode: http.StatusNoContent, Header: make(http.Header)}
			return nil
		}),
		Plugins: map[core.ExecutionPhase][]Plugin{core.ExecutionPhaseBeforeUpstream: {{
			Limits: core.InvocationLimits{MaxRequestBytes: ptr(uint64(3))}, FailurePolicy: deploymentmodel.FailurePolicyOpen,
		}}},
	}
	exchange := &Exchange{Request: core.RequestContext{Body: []byte("large"), Header: make(http.Header)}}
	require.NoError(t, p.Execute(context.Background(), exchange))
	assert.False(t, invoked)
	assert.Equal(t, http.StatusNoContent, exchange.Response.StatusCode)
}
