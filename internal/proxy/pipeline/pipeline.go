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
	"fmt"
	"net/http"

	"github.com/google/uuid"
	deploymentmodel "github.com/mikhail5545/wasmforge/internal/models/deployment"
	"github.com/mikhail5545/wasmforge/internal/runtime/core"
)

type Authenticator interface {
	Authenticate(context.Context, *Exchange) (core.Outcome, error)
}

type AuthenticatorFunc func(context.Context, *Exchange) (core.Outcome, error)

func (f AuthenticatorFunc) Authenticate(ctx context.Context, exchange *Exchange) (core.Outcome, error) {
	return f(ctx, exchange)
}

type Terminal interface {
	Execute(context.Context, *Exchange) error
}

type Plugin struct {
	Ref             core.ModuleRef
	Phase           core.ExecutionPhase
	Config          []byte
	Limits          core.InvocationLimits
	FailurePolicy   deploymentmodel.FailurePolicy
	FailureResponse *deploymentmodel.FailureResponse
	limiter         chan struct{}
}

type Exchange struct {
	Request  core.RequestContext
	Response *Response
	Auth     *core.AuthContext
	RouteID  uuid.UUID
	Err      error
}

type Response struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

type Pipeline struct {
	Runtime       core.Runtime
	Authenticator Authenticator
	Terminal      Terminal
	Plugins       map[core.ExecutionPhase][]Plugin
	Deployments   []DeploymentMetadata
}

// Execute executes deployments in phases.
func (p *Pipeline) Execute(ctx context.Context, exchange *Exchange) error {
	if p.Runtime == nil {
		return fmt.Errorf("pipeline runtime is required")
	}
	if p.Terminal == nil {
		return fmt.Errorf("pipeline terminal is required")
	}

	stopped, err := p.runPhase(ctx, exchange, core.ExecutionPhaseBeforeAuth, false)
	if err != nil || stopped {
		return err
	}
	if p.Authenticator != nil {
		outcome, err := p.Authenticator.Authenticate(ctx, exchange)
		if err != nil {
			return p.handleError(ctx, exchange, err)
		}
		switch outcome {
		case "", core.OutcomeContinue:
		case core.OutcomeRespond, core.OutcomeReject:
			ensureResponse(exchange, http.StatusUnauthorized)
			return nil
		default:
			return p.handleError(ctx, exchange, fmt.Errorf("invalid authentication outcome %q", outcome))
		}
	}
	stopped, err = p.runPhase(ctx, exchange, core.ExecutionPhaseAfterAuth, false)
	if err != nil || stopped {
		return err
	}
	stopped, err = p.runPhase(ctx, exchange, core.ExecutionPhaseBeforeUpstream, false)
	if err != nil || stopped {
		return err
	}
	if err := p.Terminal.Execute(ctx, exchange); err != nil {
		return p.handleError(ctx, exchange, err)
	}
	_, err = p.runPhase(ctx, exchange, core.ExecutionPhaseAfterUpstream, true)
	if err != nil {
		return p.handleError(ctx, exchange, err)
	}
	return nil
}

func (p *Pipeline) runPhase(ctx context.Context, exchange *Exchange, phase core.ExecutionPhase, reverse bool) (bool, error) {
	plugins := p.Plugins[phase]
	for n := 0; n < len(plugins); n++ {
		i := n
		if reverse {
			i = len(plugins) - 1 - n
		}
		plugin := plugins[i]
		if err := enforceBodyLimits(exchange, plugin.Limits); err != nil {
			if stop, propagated := p.handleDeploymentFailure(exchange, plugin.FailurePolicy, plugin.FailureResponse, err); stop {
				return exchange.Response != nil, propagated
			}
			continue
		}
		if err := acquire(plugin.limiter); err != nil {
			if stop, failure := p.handleDeploymentFailure(exchange, plugin.FailurePolicy, plugin.FailureResponse, err); stop {
				return exchange.Response != nil, failure
			}
			continue
		}
		var response *core.ResponseContext
		if exchange.Response != nil {
			response = &core.ResponseContext{
				StatusCode: exchange.Response.StatusCode,
				Header:     cloneHeaders(exchange.Response.Header),
				Body:       append([]byte(nil), exchange.Response.Body...),
			}
		}
		request := exchange.Request
		request.Header = cloneHeaders(exchange.Request.Header)
		request.Body = append([]byte(nil), exchange.Request.Body...)
		invokeCtx := ctx
		var cancel context.CancelFunc
		if limitDefined(plugin.Limits.Timeout) {
			invokeCtx, cancel = context.WithTimeout(ctx, *plugin.Limits.Timeout)
		}
		result, err := p.Runtime.Invoke(invokeCtx, core.InvocationRequest{
			Context: core.Context{Request: &request, Response: response, Auth: exchange.Auth, RouteID: exchange.RouteID},
			Ref:     plugin.Ref, ExecutionMode: core.ExecutionModePlugin, ExecutionPhase: phase,
			Config: append([]byte(nil), plugin.Config...),
			Limits: plugin.Limits,
		})
		if cancel != nil {
			cancel()
		}
		release(plugin.limiter)
		if err != nil {
			failure := fmt.Errorf("invoke %s plugin: %w", phase, err)
			if stop, propagated := p.handleDeploymentFailure(exchange, plugin.FailurePolicy, plugin.FailureResponse, failure); stop {
				return exchange.Response != nil, propagated
			}
			continue
		}
		if err := enforceResultBodyLimits(exchange, result, plugin.Limits); err != nil {
			if stop, propagated := p.handleDeploymentFailure(exchange, plugin.FailurePolicy, plugin.FailureResponse, err); stop {
				return exchange.Response != nil, propagated
			}
			continue
		}
		exchange.Request = request
		applyResult(exchange, result)
		switch result.EffectiveOutcome() {
		case "", core.OutcomeContinue:
			continue
		case core.OutcomeRespond:
			ensureResponse(exchange, http.StatusOK)
			return true, nil
		case core.OutcomeReject:
			ensureResponse(exchange, http.StatusForbidden)
			return true, nil
		default:
			failure := fmt.Errorf("invalid plugin outcome %q", result.EffectiveOutcome())
			if stop, propagated := p.handleDeploymentFailure(exchange, plugin.FailurePolicy, plugin.FailureResponse, failure); stop {
				return exchange.Response != nil, propagated
			}
			continue
		}
	}
	return false, nil
}

var ErrConcurrencyLimit = fmt.Errorf("deployment concurrency limit reached")

func acquire(limiter chan struct{}) error {
	if limiter == nil {
		return nil
	}
	select {
	case limiter <- struct{}{}:
		return nil
	default:
		return ErrConcurrencyLimit
	}
}

func release(limiter chan struct{}) {
	if limiter != nil {
		<-limiter
	}
}

func (p *Pipeline) handleDeploymentFailure(exchange *Exchange, policy deploymentmodel.FailurePolicy, response *deploymentmodel.FailureResponse, cause error) (bool, error) {
	switch policy {
	case deploymentmodel.FailurePolicyOpen, deploymentmodel.FailurePolicyContinuePipeline:
		return false, nil
	case deploymentmodel.FailurePolicyReturnResponse:
		if response == nil {
			return true, fmt.Errorf("failure response is not defined for deployment with failure policy: %s", policy)
		}
		exchange.Response = &Response{
			StatusCode: response.StatusCode,
			Header:     cloneHTTPHeader(response.Headers),
			Body:       response.Body,
		}
		return true, nil
	default:
		exchange.Err = cause
		return true, cause
	}
}

func enforceBodyLimits(exchange *Exchange, limits core.InvocationLimits) error {
	if limitDefined(limits.MaxRequestBytes) && uint64(len(exchange.Request.Body)) > *limits.MaxRequestBytes {
		return fmt.Errorf("request body exceeds deployment limit of %d bytes", limits.MaxRequestBytes)
	}
	if exchange.Response != nil && limitDefined(limits.MaxResponseBytes) && uint64(len(exchange.Response.Body)) > *limits.MaxResponseBytes {
		return fmt.Errorf("response body exceeds deployment limit of %d bytes", limits.MaxResponseBytes)
	}
	return nil
}

func enforceResultBodyLimits(exchange *Exchange, result core.InvocationResult, limits core.InvocationLimits) error {
	requestBytes := uint64(len(exchange.Request.Body))
	if result.RequestPatch != nil && result.RequestPatch.Body != nil {
		requestBytes = uint64(len(*result.RequestPatch.Body))
	}
	if limitDefined(limits.MaxRequestBytes) && requestBytes > *limits.MaxRequestBytes {
		return fmt.Errorf("request body exceeds deployment limit of %d bytes", limits.MaxRequestBytes)
	}
	responseBytes := uint64(0)
	if exchange.Response != nil {
		responseBytes = uint64(len(exchange.Response.Body))
	}
	if result.ResponsePatch != nil && result.ResponsePatch.Body != nil {
		responseBytes = uint64(len(*result.ResponsePatch.Body))
	}
	if limitDefined(limits.MaxResponseBytes) && responseBytes > *limits.MaxResponseBytes {
		return fmt.Errorf("response body exceeds deployment limit of %d bytes", limits.MaxResponseBytes)
	}
	return nil
}

func (p *Pipeline) handleError(ctx context.Context, exchange *Exchange, cause error) error {
	exchange.Err = cause
	stopped, err := p.runPhase(ctx, exchange, core.ExecutionPhaseOnError, true)
	if err != nil {
		return fmt.Errorf("handle pipeline error %w: %v", cause, err)
	}
	if stopped || exchange.Response != nil {
		return nil
	}
	return cause
}

func applyResult(exchange *Exchange, result core.InvocationResult) {
	if patch := result.RequestPatch; patch != nil {
		if patch.Method != nil {
			exchange.Request.Method = *patch.Method
		}
		applyHeaders(exchange.Request.Header, patch.Headers)
		if patch.Body != nil {
			exchange.Request.Body = append([]byte(nil), *patch.Body...)
		}
	}
	if patch := result.ResponsePatch; patch != nil {
		ensureResponse(exchange, http.StatusOK)
		applyHeaders(exchange.Response.Header, patch.Headers)
		if patch.StatusCode != nil {
			exchange.Response.StatusCode = *patch.StatusCode
		}
		if patch.Body != nil {
			exchange.Response.Body = append([]byte(nil), *patch.Body...)
			exchange.Response.Header.Del("Content-Length")
		}
	}
}

func applyHeaders(headers map[string][]string, patch core.HeaderPatch) {
	if headers == nil {
		return
	}
	for _, key := range patch.Remove {
		delete(headers, http.CanonicalHeaderKey(key))
	}
	for key, values := range patch.Set {
		headers[http.CanonicalHeaderKey(key)] = append([]string(nil), values...)
	}
	for key, values := range patch.Add {
		headers[http.CanonicalHeaderKey(key)] = append(headers[http.CanonicalHeaderKey(key)], values...)
	}
}

func ensureResponse(exchange *Exchange, defaultStatus int) {
	if exchange.Response == nil {
		exchange.Response = &Response{StatusCode: defaultStatus, Header: make(http.Header)}
	}
	if exchange.Response.Header == nil {
		exchange.Response.Header = make(http.Header)
	}
	if exchange.Response.StatusCode == 0 {
		exchange.Response.StatusCode = defaultStatus
	}
}

func cloneHeaders(headers map[string][]string) map[string][]string {
	if headers == nil {
		return nil
	}
	clone := make(map[string][]string, len(headers))
	for key, values := range headers {
		clone[key] = append([]string(nil), values...)
	}
	return clone
}

func limitDefined[T ~uint64 | ~uint32 | ~int64](limit *T) bool {
	return limit != nil && *limit > 0
}
