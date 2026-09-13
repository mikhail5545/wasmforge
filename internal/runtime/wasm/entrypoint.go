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

package wasm

import (
	"fmt"

	"github.com/mikhail5545/wasmforge/internal/runtime/core"
	"github.com/tetratelabs/wazero/api"
)

func resolveEntrypoint(module api.Module, mode core.ExecutionMode, phase core.ExecutionPhase) (api.Function, error) {
	candidates := entrypointCandidates(mode, phase)
	for _, name := range candidates {
		if function := module.ExportedFunction(name); function != nil {
			return function, nil
		}
	}
	return nil, fmt.Errorf("module exports none of the required entrypoints %v", candidates)
}

func entrypointCandidates(mode core.ExecutionMode, phase core.ExecutionPhase) []string {
	if mode == core.ExecutionModeApp {
		return []string{"handle_request", "on_request"}
	}
	switch phase {
	case core.ExecutionPhaseBeforeAuth:
		return []string{"before_auth", "on_request"}
	case core.ExecutionPhaseAfterAuth:
		return []string{"after_auth", "on_request"}
	case core.ExecutionPhaseBeforeUpstream, core.ExecutionPhaseOnRequest:
		return []string{"before_upstream", "on_request"}
	case core.ExecutionPhaseAfterUpstream, core.ExecutionPhaseOnResponse:
		return []string{"after_upstream", "on_response"}
	case core.ExecutionPhaseOnError:
		return []string{"on_error"}
	default:
		return []string{string(phase)}
	}
}
