package pipeline

import (
	"context"
	"fmt"
	"net/http"

	"github.com/mikhail5545/wasmforge/internal/runtime/core"
)

// AppTerminal invokes a WASM app as the terminal logic unit for a route.
type AppTerminal struct {
	Runtime core.Runtime
	Ref     core.ModuleRef
	Config  []byte
}

func (t AppTerminal) Execute(ctx context.Context, exchange *Exchange) error {
	if t.Runtime == nil {
		return fmt.Errorf("app terminal runtime is required")
	}
	result, err := t.Runtime.Invoke(ctx, core.InvocationRequest{
		Context: core.Context{Request: &exchange.Request, Auth: exchange.Auth, RouteID: exchange.RouteID},
		Ref:     t.Ref, ExecutionMode: core.ExecutionModeApp, ExecutionPhase: core.ExecutionPhaseTerminal,
		Config: append([]byte(nil), t.Config...),
	})
	if err != nil {
		return fmt.Errorf("invoke app: %w", err)
	}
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
