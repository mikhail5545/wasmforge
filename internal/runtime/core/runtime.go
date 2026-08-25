/*
 * Copyright (c) 2026. Mikhail Kulik
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU Affero General Public License as published
 * by the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU Affero General Public License for more details.
 *
 * You should have received a copy of the GNU Affero General Public License
 * along with this program.  If not, see <https://www.gnu.org/licenses/>.
 */

package core

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/storage/core"
)

type (
	Outcome        string
	ResponseAction = Outcome // Deprecated: use Outcome.
	ExecutionMode  string
	ExecutionPhase string

	InvocationRequest struct {
		Context Context

		Ref ModuleRef

		ExecutionMode  ExecutionMode
		ExecutionPhase ExecutionPhase
		Config         json.RawMessage
		Limits         InvocationLimits
	}

	InvocationLimits struct {
		Timeout          time.Duration
		MaxMemoryBytes   uint64
		Fuel             uint64
		MaxRequestBytes  uint64
		MaxResponseBytes uint64
		MaxHostCalls     uint64
	}

	InvocationResult struct {
		Outcome     Outcome
		Action      ResponseAction // Deprecated: used by the legacy HTTP adapter.
		Interrupted bool
		Mutated     bool

		RequestMutations  RequestMutations  // Deprecated: use RequestPatch.
		ResponseMutations ResponseMutations // Deprecated: use ResponsePatch.
		RequestPatch      *RequestPatch
		ResponsePatch     *ResponsePatch
	}

	RequestPatch struct {
		Method  *string
		Headers HeaderPatch
		Body    *[]byte
	}

	ResponsePatch struct {
		Headers    HeaderPatch
		Body       *[]byte
		StatusCode *int
	}

	HeaderPatch struct {
		Set    map[string][]string
		Add    map[string][]string
		Remove []string
	}

	RequestMutations struct {
		Headers map[string][]string
		Method  string
		Body    []byte
	}

	ResponseMutations struct {
		Headers    map[string][]string
		Body       []byte
		StatusCode int
	}

	// ModuleRef references individual module by one of the unique identifiers.
	// Must specify on of:
	//
	// 	- ID
	// 	- Name, Version and ProjectID
	// 	- Ref
	ModuleRef struct {
		ID        *uuid.UUID
		ProjectID *uuid.UUID
		Name      *string
		Version   *string
		Ref       *core.ObjectRef
	}
)

const (
	// ResponseActionContinue continue middleware chain (for [ExecutionModePlugin])
	OutcomeContinue Outcome = "continue"
	// ResponseActionRespond interrupt middleware chain and respond immediately with the provided
	// response (for [ExecutionModePlugin]), for [ExecutionModeFunction] this is expected behaviour.
	OutcomeRespond Outcome = "respond"
	// ResponseActionReject return policy rejection
	OutcomeReject Outcome = "reject"

	// Deprecated compatibility names for the legacy HTTP adapter.
	ResponseActionContinue = OutcomeContinue
	ResponseActionRespond  = OutcomeRespond
	ResponseActionReject   = OutcomeReject
	// ResponseActionError internal module error / unexpected behaviour.
	ResponseActionError ResponseAction = "error"

	ExecutionModePlugin ExecutionMode = "plugin"
	ExecutionModeApp    ExecutionMode = "app"
	// Deprecated: use ExecutionModeApp.
	ExecutionModeFunction = ExecutionModeApp

	ExecutionPhaseBeforeAuth ExecutionPhase = "before_auth"
	ExecutionPhaseAfterAuth  ExecutionPhase = "after_auth"
	ExecutionPhaseOnRequest  ExecutionPhase = "on-request"
	// ExecutionPhaseBeforeUpstream execute module before call
	// to the upstream service - exclusive for [ExecutionModePlugin].
	ExecutionPhaseBeforeUpstream ExecutionPhase = "before_upstream"
	// ExecutionPhaseAfterUpstream execute module after receiving response
	// from the upstream service - exclusive for [ExecutionModePlugin].
	ExecutionPhaseAfterUpstream ExecutionPhase = "after_upstream"
	ExecutionPhaseOnResponse    ExecutionPhase = "on-response"
	ExecutionPhaseOnError       ExecutionPhase = "on_error"
	ExecutionPhaseTerminal      ExecutionPhase = "terminal"
)

type Runtime interface {
	Invoke(ctx context.Context, req InvocationRequest) (InvocationResult, error)
	Preload(ctx context.Context, ref ModuleRef) error
	Evict(ctx context.Context, ref ModuleRef) error
	Close(ctx context.Context) error
}

func (a Outcome) String() string {
	return string(a)
}

func (r InvocationResult) EffectiveOutcome() Outcome {
	if r.Outcome != "" {
		return r.Outcome
	}
	return r.Action
}
