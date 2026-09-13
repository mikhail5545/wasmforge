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
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/runtime/core"
)

const DefaultBodyLimit int64 = 8 << 20

var ErrBodyTooLarge = errors.New("HTTP body exceeds pipeline buffer limit")

type requestKey struct{}

// HTTPHandler adapts an immutable execution pipeline to net/http. It buffers
// the final response so after_upstream plugins can safely mutate it before any
// bytes are committed to the client.
type HTTPHandler struct {
	Pipeline  *Pipeline
	BodyLimit int64
	RouteID   uuid.UUID
}

func NewHTTPHandler(p *Pipeline, bodyLimit int64, routeIDs ...uuid.UUID) http.Handler {
	var routeID uuid.UUID
	if len(routeIDs) > 0 {
		routeID = routeIDs[0]
	}
	return &HTTPHandler{Pipeline: p, BodyLimit: bodyLimit, RouteID: routeID}
}

func (h *HTTPHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.Pipeline == nil {
		http.Error(w, "pipeline is not configured", http.StatusInternalServerError)
		return
	}
	limit := h.BodyLimit
	if limit <= 0 {
		limit = DefaultBodyLimit
	}
	body, err := readBody(r.Body, limit)
	if err != nil {
		http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	exchange := &Exchange{Request: coreRequest(r, body), RouteID: h.RouteID}
	ctx := context.WithValue(r.Context(), requestKey{}, r)
	if err := h.Pipeline.Execute(ctx, exchange); err != nil {
		http.Error(w, "pipeline execution failed", http.StatusBadGateway)
		return
	}
	if exchange.Response == nil {
		http.Error(w, "pipeline produced no response", http.StatusInternalServerError)
		return
	}
	writeResponse(w, exchange.Response)
}

// HandlerTerminal adapts either a reverse proxy or WASM app HTTP handler into
// a buffered pipeline terminal.
type HandlerTerminal struct {
	Handler   http.Handler
	BodyLimit int64
}

func (t HandlerTerminal) Execute(ctx context.Context, exchange *Exchange) error {
	original, ok := ctx.Value(requestKey{}).(*http.Request)
	if !ok {
		return errors.New("pipeline HTTP request is missing from context")
	}
	if t.Handler == nil {
		return errors.New("terminal HTTP handler is required")
	}
	limit := t.BodyLimit
	if limit <= 0 {
		limit = DefaultBodyLimit
	}
	req := original.Clone(ctx)
	req.Method = exchange.Request.Method
	req.URL.Path = exchange.Request.Path
	req.URL.RawQuery = exchange.Request.RawQuery
	req.Header = cloneHTTPHeader(exchange.Request.Header)
	req.Body = io.NopCloser(bytes.NewReader(exchange.Request.Body))
	req.ContentLength = int64(len(exchange.Request.Body))

	recorder := newLimitedResponseRecorder(limit)
	t.Handler.ServeHTTP(recorder, req)
	if recorder.err != nil {
		return recorder.err
	}
	exchange.Response = &Response{
		StatusCode: recorder.statusCode,
		Header:     cloneHTTPHeader(recorder.header),
		Body:       append([]byte(nil), recorder.body.Bytes()...),
	}
	return nil
}

type limitedResponseRecorder struct {
	header      http.Header
	body        bytes.Buffer
	statusCode  int
	wroteHeader bool
	limit       int64
	err         error
}

func newLimitedResponseRecorder(limit int64) *limitedResponseRecorder {
	return &limitedResponseRecorder{header: make(http.Header), statusCode: http.StatusOK, limit: limit}
}

func (r *limitedResponseRecorder) Header() http.Header { return r.header }

func (r *limitedResponseRecorder) WriteHeader(statusCode int) {
	if r.wroteHeader {
		return
	}
	r.statusCode = statusCode
	r.wroteHeader = true
}

func (r *limitedResponseRecorder) Write(data []byte) (int, error) {
	if r.err != nil {
		return 0, r.err
	}
	if int64(r.body.Len()+len(data)) > r.limit {
		r.err = fmt.Errorf("%w: limit is %d bytes", ErrBodyTooLarge, r.limit)
		return 0, r.err
	}
	if !r.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}
	return r.body.Write(data)
}

func readBody(body io.ReadCloser, limit int64) ([]byte, error) {
	if body == nil {
		return nil, nil
	}
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%w: limit is %d bytes", ErrBodyTooLarge, limit)
	}
	return data, nil
}

func coreRequest(r *http.Request, body []byte) core.RequestContext {
	return core.RequestContext{
		Path: r.URL.Path, RawQuery: r.URL.RawQuery, Method: r.Method, Body: append([]byte(nil), body...), Header: cloneHTTPHeader(r.Header),
	}
}

func cloneHTTPHeader(header map[string][]string) http.Header {
	if header == nil {
		return make(http.Header)
	}
	clone := make(http.Header, len(header))
	for key, values := range header {
		clone[key] = append([]string(nil), values...)
	}
	return clone
}

func writeResponse(w http.ResponseWriter, response *Response) {
	for key, values := range response.Header {
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}
	status := response.StatusCode
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	_, _ = w.Write(response.Body)
}
