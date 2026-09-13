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
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mikhail5545/wasmforge/internal/runtime/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHTTPHandlerBuffersTerminalForAfterUpstreamMutation(t *testing.T) {
	newBody := []byte("rewritten")
	status := http.StatusAccepted
	runtime := runtimeStub{invoke: func(req core.InvocationRequest) (core.InvocationResult, error) {
		require.NotNil(t, req.Context.Response)
		assert.Equal(t, "upstream", string(req.Context.Response.Body))
		return core.InvocationResult{Outcome: core.OutcomeContinue, ResponsePatch: &core.ResponsePatch{
			Body: &newBody, StatusCode: &status, Headers: core.HeaderPatch{Set: map[string][]string{"X-Plugin": {"ran"}}},
		}}, nil
	}}
	terminal := HandlerTerminal{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "request", readString(t, r.Body))
		w.Header().Set("Content-Length", "8")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("upstream"))
	})}
	p := &Pipeline{Runtime: runtime, Terminal: terminal, Plugins: map[core.ExecutionPhase][]Plugin{
		core.ExecutionPhaseAfterUpstream: {{}},
	}}
	handler := NewHTTPHandler(p, 1024)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/items", strings.NewReader("request"))
	handler.ServeHTTP(recorder, request)

	assert.Equal(t, http.StatusAccepted, recorder.Code)
	assert.Equal(t, "rewritten", recorder.Body.String())
	assert.Equal(t, "ran", recorder.Header().Get("X-Plugin"))
	assert.Empty(t, recorder.Header().Get("Content-Length"))
}

func TestHTTPHandlerAppliesRequestMutationToTerminal(t *testing.T) {
	method := http.MethodPatch
	body := []byte("changed")
	runtime := runtimeStub{invoke: func(core.InvocationRequest) (core.InvocationResult, error) {
		return core.InvocationResult{Outcome: core.OutcomeContinue, RequestPatch: &core.RequestPatch{
			Method: &method, Body: &body, Headers: core.HeaderPatch{Set: map[string][]string{"X-Plugin": {"yes"}}},
		}}, nil
	}}
	terminal := HandlerTerminal{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPatch, r.Method)
		assert.Equal(t, "changed", readString(t, r.Body))
		assert.Equal(t, "yes", r.Header.Get("X-Plugin"))
		w.WriteHeader(http.StatusNoContent)
	})}
	p := &Pipeline{Runtime: runtime, Terminal: terminal, Plugins: map[core.ExecutionPhase][]Plugin{
		core.ExecutionPhaseBeforeUpstream: {{}},
	}}

	recorder := httptest.NewRecorder()
	NewHTTPHandler(p, 1024).ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/", strings.NewReader("original")))
	assert.Equal(t, http.StatusNoContent, recorder.Code)
}

func TestHTTPHandlerRejectsOversizedRequest(t *testing.T) {
	p := &Pipeline{Runtime: runtimeStub{invoke: func(core.InvocationRequest) (core.InvocationResult, error) {
		return core.InvocationResult{}, nil
	}}, Terminal: terminalFunc(func(context.Context, *Exchange) error { return nil })}
	recorder := httptest.NewRecorder()
	NewHTTPHandler(p, 3).ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/", strings.NewReader("four")))
	assert.Equal(t, http.StatusRequestEntityTooLarge, recorder.Code)
}

func TestHandlerTerminalReportsOversizedResponse(t *testing.T) {
	terminal := HandlerTerminal{BodyLimit: 3, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("four"))
	})}
	exchange := &Exchange{Request: core.RequestContext{Method: http.MethodGet, Header: make(http.Header)}}
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	err := terminal.Execute(context.WithValue(context.Background(), requestKey{}, request), exchange)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrBodyTooLarge))
}

func readString(t *testing.T, reader io.Reader) string {
	t.Helper()
	data, err := io.ReadAll(reader)
	require.NoError(t, err)
	return string(data)
}
