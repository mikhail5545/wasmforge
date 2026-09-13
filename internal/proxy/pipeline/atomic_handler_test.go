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
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mikhail5545/wasmforge/internal/runtime/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAtomicHTTPHandlerSwapsCompletePlan(t *testing.T) {
	runtime := runtimeStub{invoke: func(core.InvocationRequest) (core.InvocationResult, error) {
		return core.InvocationResult{Outcome: core.OutcomeContinue}, nil
	}}
	plan := func(body string) *Pipeline {
		return &Pipeline{Runtime: runtime, Terminal: terminalFunc(func(_ context.Context, exchange *Exchange) error {
			exchange.Response = &Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: []byte(body)}
			return nil
		})}
	}

	handler, err := NewAtomicHandlerFromPipeline(plan("old"), 1024)
	require.NoError(t, err)
	first := httptest.NewRecorder()
	handler.ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/", nil))
	assert.Equal(t, "old", first.Body.String())

	require.NoError(t, handler.SwapPipeline(plan("new"), 1024))
	second := httptest.NewRecorder()
	handler.ServeHTTP(second, httptest.NewRequest(http.MethodGet, "/", nil))
	assert.Equal(t, "new", second.Body.String())
}

func TestAtomicHTTPHandlerRejectsIncompletePlan(t *testing.T) {
	_, err := NewAtomicHandlerFromPipeline(&Pipeline{}, 0)
	require.ErrorContains(t, err, "runtime")
}
