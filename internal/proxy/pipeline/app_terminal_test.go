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
	"testing"

	"github.com/mikhail5545/wasmforge/internal/runtime/core"
	"github.com/stretchr/testify/require"
)

func TestAppTerminalRejectsContinueOutcome(t *testing.T) {
	runtime := runtimeStub{invoke: func(req core.InvocationRequest) (core.InvocationResult, error) {
		require.Equal(t, core.ExecutionModeApp, req.ExecutionMode)
		return core.InvocationResult{Outcome: core.OutcomeContinue}, nil
	}}
	err := (AppTerminal{Runtime: runtime}).Execute(context.Background(), &Exchange{})
	require.ErrorContains(t, err, "non-terminal outcome")
}
