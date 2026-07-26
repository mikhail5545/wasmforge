package pipeline

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/mikhail5545/wasmforge/internal/runtime/core"
)

// AuthSnapshot extracts runtime-owned authentication state after the wrapped
// middleware has processed a request.
type AuthSnapshot func(*http.Request) *core.AuthContext

// MiddlewareAuthenticator adapts an existing net/http authentication
// middleware to the pipeline contract. A middleware that does not call next
// is treated as an intentional authentication response.
type MiddlewareAuthenticator struct {
	Middleware func(http.Handler) http.Handler
	Snapshot   AuthSnapshot
	BodyLimit  int64
}

func (a MiddlewareAuthenticator) Authenticate(ctx context.Context, exchange *Exchange) (core.Outcome, error) {
	if a.Middleware == nil {
		return "", errors.New("authentication middleware is required")
	}
	original, ok := ctx.Value(requestKey{}).(*http.Request)
	if !ok {
		return "", errors.New("pipeline HTTP request is missing from context")
	}
	limit := a.BodyLimit
	if limit <= 0 {
		limit = DefaultBodyLimit
	}
	req := original.Clone(ctx)
	applyExchangeRequest(req, exchange)
	recorder := newLimitedResponseRecorder(limit)
	continued := false
	var downstreamRequest *http.Request
	next := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		continued = true
		downstreamRequest = r
	})
	a.Middleware(next).ServeHTTP(recorder, req)
	if recorder.err != nil {
		return "", recorder.err
	}
	if !continued {
		exchange.Response = &Response{
			StatusCode: recorder.statusCode, Headers: cloneHTTPHeader(recorder.header), Body: append([]byte(nil), recorder.body.Bytes()...),
		}
		return core.OutcomeRespond, nil
	}
	if downstreamRequest == nil {
		return "", errors.New("authentication middleware continued without a request")
	}
	body, err := readBody(downstreamRequest.Body, limit)
	if err != nil {
		return "", err
	}
	exchange.Request = coreRequest(downstreamRequest, body)
	downstreamRequest.Body = io.NopCloser(bytes.NewReader(body))
	if a.Snapshot != nil {
		exchange.Auth = a.Snapshot(downstreamRequest)
	}
	return core.OutcomeContinue, nil
}

func applyExchangeRequest(req *http.Request, exchange *Exchange) {
	req.Method = exchange.Request.Method
	req.URL.Path = exchange.Request.Path
	req.Header = cloneHTTPHeader(exchange.Request.Headers)
	req.Body = io.NopCloser(bytes.NewReader(exchange.Request.Body))
	req.ContentLength = int64(len(exchange.Request.Body))
}
