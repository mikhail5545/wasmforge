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
	"testing"

	"github.com/mikhail5545/wasmforge/internal/runtime/core"
	"github.com/stretchr/testify/assert"
)

func TestEntrypointCandidatesPreserveV1Compatibility(t *testing.T) {
	assert.Equal(t, []string{"before_auth", "on_request"}, entrypointCandidates(core.ExecutionModePlugin, core.ExecutionPhaseBeforeAuth))
	assert.Equal(t, []string{"after_upstream", "on_response"}, entrypointCandidates(core.ExecutionModePlugin, core.ExecutionPhaseAfterUpstream))
	assert.Equal(t, []string{"handle_request", "on_request"}, entrypointCandidates(core.ExecutionModeApp, core.ExecutionPhaseTerminal))
}
