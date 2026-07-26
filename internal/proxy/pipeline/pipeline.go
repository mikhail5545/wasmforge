package pipeline

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/uuid"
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
	Ref    core.ModuleRef
	Phase  core.ExecutionPhase
	Config []byte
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
	Headers    http.Header
	Body       []byte
}

type Pipeline struct {
	Runtime       core.Runtime
	Authenticator Authenticator
	Terminal      Terminal
	Plugins       map[core.ExecutionPhase][]Plugin
}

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
		var response *core.ResponseContext
		if exchange.Response != nil {
			response = &core.ResponseContext{
				StatusCode: exchange.Response.StatusCode,
				Headers:    cloneHeaders(exchange.Response.Headers),
				Body:       append([]byte(nil), exchange.Response.Body...),
			}
		}
		result, err := p.Runtime.Invoke(ctx, core.InvocationRequest{
			Context: core.Context{Request: &exchange.Request, Response: response, Auth: exchange.Auth, RouteID: exchange.RouteID},
			Ref:     plugin.Ref, ExecutionMode: core.ExecutionModePlugin, ExecutionPhase: phase,
			Config: append([]byte(nil), plugin.Config...),
		})
		if err != nil {
			return false, fmt.Errorf("invoke %s plugin: %w", phase, err)
		}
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
			return false, fmt.Errorf("invalid plugin outcome %q", result.EffectiveOutcome())
		}
	}
	return false, nil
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
		applyHeaders(exchange.Request.Headers, patch.Headers)
		if patch.Body != nil {
			exchange.Request.Body = append([]byte(nil), (*patch.Body)...)
		}
	}
	if patch := result.ResponsePatch; patch != nil {
		ensureResponse(exchange, http.StatusOK)
		applyHeaders(exchange.Response.Headers, patch.Headers)
		if patch.StatusCode != nil {
			exchange.Response.StatusCode = *patch.StatusCode
		}
		if patch.Body != nil {
			exchange.Response.Body = append([]byte(nil), (*patch.Body)...)
			exchange.Response.Headers.Del("Content-Length")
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
		exchange.Response = &Response{StatusCode: defaultStatus, Headers: make(http.Header)}
	}
	if exchange.Response.Headers == nil {
		exchange.Response.Headers = make(http.Header)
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
