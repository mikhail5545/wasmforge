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

package v1

import (
	"context"
	"testing"

	"github.com/mikhail5545/wasmforge/internal/runtime/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInvocationStateIsExplicitAndVersionOwned(t *testing.T) {
	state := &State{Context: core.Context{Request: &core.RequestContext{Path: "/v1"}}, Config: []byte(`{"enabled":true}`)}
	ctx := WithState(context.Background(), state)

	loaded, ok := FromContext(ctx)
	require.True(t, ok)
	assert.Same(t, state, loaded)
	assert.Equal(t, "/v1", loaded.Context.Request.Path)
}

func TestStableStatusCodesDoNotOverlap(t *testing.T) {
	assert.NotEqual(t, StatusNotFound, StatusInvalidMemory)
	assert.NotEqual(t, StatusInvalidMemory, StatusInvalidArgument)
}
