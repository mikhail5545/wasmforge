package pipeline

import (
	"context"
	"fmt"
	"net/http"

	deploymentmodel "github.com/mikhail5545/wasmforge/internal/models/deployment"
	"github.com/mikhail5545/wasmforge/internal/runtime/core"
)

// AppTerminal invokes a WASM app as the terminal logic unit for a route.
type AppTerminal struct {
	Runtime         core.Runtime
	Ref             core.ModuleRef
	Config          []byte
	Limits          core.InvocationLimits
	FailurePolicy   deploymentmodel.FailurePolicy
	FailureResponse deploymentmodel.FailureResponse
	limiter         chan struct{}
}

func (t AppTerminal) Execute(ctx context.Context, exchange *Exchange) error {
	if t.Runtime == nil {
		return fmt.Errorf("app terminal runtime is required")
	}
	if err := enforceBodyLimits(exchange, t.Limits); err != nil {
		return t.handleFailure(exchange, err)
	}
	if err := acquire(t.limiter); err != nil {
		return t.handleFailure(exchange, err)
	}
	defer release(t.limiter)
	invokeCtx := ctx
	var cancel context.CancelFunc
	if t.Limits.Timeout > 0 {
		invokeCtx, cancel = context.WithTimeout(ctx, t.Limits.Timeout)
		defer cancel()
	}
	request := exchange.Request
	request.Headers = cloneHeaders(exchange.Request.Headers)
	request.Body = append([]byte(nil), exchange.Request.Body...)
	result, err := t.Runtime.Invoke(invokeCtx, core.InvocationRequest{
		Context: core.Context{Request: &request, Auth: exchange.Auth, RouteID: exchange.RouteID},
		Ref:     t.Ref, ExecutionMode: core.ExecutionModeApp, ExecutionPhase: core.ExecutionPhaseTerminal,
		Config: append([]byte(nil), t.Config...),
		Limits: t.Limits,
	})
	if err != nil {
		return t.handleFailure(exchange, fmt.Errorf("invoke app: %w", err))
	}
	if err := enforceResultBodyLimits(exchange, result, t.Limits); err != nil {
		return t.handleFailure(exchange, err)
	}
	exchange.Request = request
	applyResult(exchange, result)
	switch result.EffectiveOutcome() {
	case core.OutcomeRespond:
		ensureResponse(exchange, http.StatusOK)
		return nil
	case core.OutcomeReject:
		ensureResponse(exchange, http.StatusForbidden)
		return nil
	case core.OutcomeContinue, "":
		return fmt.Errorf("app returned non-terminal outcome %q", result.EffectiveOutcome())
	default:
		return fmt.Errorf("app returned invalid outcome %q", result.EffectiveOutcome())
	}
}

func (t AppTerminal) handleFailure(exchange *Exchange, cause error) error {
	switch t.FailurePolicy {
	case deploymentmodel.FailurePolicyReturnResponse:
		exchange.Response = &Response{StatusCode: t.FailureResponse.StatusCode, Headers: cloneHTTPHeader(t.FailureResponse.Headers), Body: []byte(t.FailureResponse.Body)}
		return nil
	case deploymentmodel.FailurePolicyOpen, deploymentmodel.FailurePolicyContinuePipeline:
		return fmt.Errorf("terminal app cannot continue after failure: %w", cause)
	default:
		return cause
	}
}
