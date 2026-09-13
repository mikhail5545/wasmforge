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
	"errors"
	"net/http"
	"sync/atomic"
)

// AtomicHandler keeps a stable route handler while allowing its immutable
// execution plan to be replaced without locking request processing.
type AtomicHandler struct {
	current atomic.Pointer[handlerState]
}

type handlerState struct {
	handler http.Handler
}

func NewAtomicHandler(handler http.Handler) *AtomicHandler {
	h := &AtomicHandler{}
	h.Swap(handler)
	return h
}

func NewAtomicHandlerFromPipeline(p *Pipeline, bodyLimit int64) (*AtomicHandler, error) {
	h := &AtomicHandler{}
	if err := h.SwapPipeline(p, bodyLimit); err != nil {
		return nil, err
	}
	return h, nil
}

func (h *AtomicHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	state := h.current.Load()
	if state == nil {
		http.Error(w, "route execution plan is unavailable", http.StatusServiceUnavailable)
		return
	}
	state.handler.ServeHTTP(w, r)
}

// SwapPipeline atomically replaces the current execution plan with a new one.
// This affects only deployments that are defined on the route, all other configurations such as allowed methods,
// method limits, etc. are not affected.
func (h *AtomicHandler) SwapPipeline(p *Pipeline, bodyLimit int64) error {
	if p == nil {
		return errors.New("pipeline is required")
	}
	if p.Runtime == nil {
		return errors.New("pipeline runtime is required")
	}
	if p.Terminal == nil {
		return errors.New("pipeline terminal is required")
	}
	h.current.Store(&handlerState{handler: NewHTTPHandler(p, bodyLimit)})
	return nil
}

// Swap swaps the current handler with a new one. This is useful for hot-swapping the base handler
// without re-initializing the entire execution plan. This can be used to change the
// whole route handler for allowed methods, method limits, etc.
func (h *AtomicHandler) Swap(next http.Handler) {
	h.current.Store(&handlerState{handler: next})
}
