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

package middleware

import (
	"fmt"
	"io"
	"net/http"

	"github.com/mikhail5545/wasmforge/internal/proxy/reqctx"
	"github.com/mikhail5545/wasmforge/internal/runtime/core"
	"go.uber.org/zap"
)

type (
	WasmMiddleware struct {
		logger       *zap.Logger
		runtime      core.Runtime
		ref          core.ModuleRef
		pluginConfig *string
	}
)

func (m *WasmMiddleware) ServeHTTP(w http.ResponseWriter, r *http.Request, next http.Handler) {
	state := reqctx.RequestStateFromContextSafe(r.Context())
	if state == nil {
		state = &reqctx.RequestState{}
	}
	state.Interrupted = false
	state.StatusCode = 0
	state.Body = nil
	reqLogger := m.logger.With(zap.String("path", r.URL.Path), zap.String("method", r.Method))

	ctx := r.Context()
	ctx = reqctx.WithRequestState(ctx, state)
	ctx = reqctx.WithLogger(ctx, reqLogger)
	ctx = reqctx.WithRequest(ctx, r)
	ctx = reqctx.WithJSONConfig(ctx, m.pluginConfig)

	// Extract headers
	headers := make(map[string][]string, len(r.Header))
	for k, v := range r.Header {
		headers[k] = v
	}

	// Extract body
	var bodyBytes []byte
	if r.Body != nil {
		b, err := io.ReadAll(r.Body)
		if err == nil {
			bodyBytes = b
			// We won't restore r.Body here since in the proxy architecture, plugins could consume it.
			// Or we should ideally restore it if the next middleware needs it. For now keeping it simple as it was.
		}
	}

	reqContext := &core.RequestContext{
		Path:    r.URL.Path,
		Method:  r.Method,
		Headers: headers,
		Body:    bodyBytes,
	}

	coreCtx := core.Context{
		Request: reqContext,
		Auth:    state.RuntimeAuthContext(),
		RouteID: state.RouteID,
	}
	ctx = core.WithContext(ctx, &coreCtx)

	req := core.InvocationRequest{
		Context:        coreCtx,
		Ref:            m.ref,
		ExecutionMode:  core.ExecutionModePlugin,
		ExecutionPhase: core.ExecutionPhaseOnRequest,
		Config:         configBytes(m.pluginConfig),
	}

	res, err := m.runtime.Invoke(ctx, req)
	if err != nil {
		reqLogger.Error("plugin crashed during execution", zap.Error(fmt.Errorf("invoke call failed: %w", err)))
		http.Error(w, "Plugin Error", http.StatusInternalServerError)
		return
	}

	if res.Action == core.ResponseActionError {
		reqLogger.Error("plugin returned internal error")
		http.Error(w, "Plugin Error", http.StatusInternalServerError)
		return
	}

	if res.Interrupted || res.Action == core.ResponseActionRespond || res.Action == core.ResponseActionReject {
		reqLogger.Info("Request was interrupted by plugin, skipping remaining middlewares and proxying",
			zap.Int("status_code", res.ResponseMutations.StatusCode))

		for k, v := range res.ResponseMutations.Headers {
			for _, val := range v {
				w.Header().Add(k, val)
			}
		}

		statusCode := res.ResponseMutations.StatusCode
		if statusCode == 0 {
			statusCode = http.StatusOK
		}
		w.WriteHeader(statusCode)

		if len(res.ResponseMutations.Body) > 0 {
			if _, err := w.Write(res.ResponseMutations.Body); err != nil {
				reqLogger.Error("failed to write response body", zap.Error(err))
			}
		}
		return
	}

	// Apply request mutations before forwarding
	if res.Mutated {
		if res.RequestMutations.Method != "" {
			r.Method = res.RequestMutations.Method
		}
		for k, v := range res.RequestMutations.Headers {
			r.Header.Del(k)
			for _, val := range v {
				r.Header.Add(k, val)
			}
		}
	}

	next.ServeHTTP(w, r)
}

func configBytes(value *string) []byte {
	if value == nil {
		return nil
	}
	return []byte(*value)
}
