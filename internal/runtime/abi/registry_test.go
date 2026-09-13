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

package abi

import (
	"context"
	"testing"

	"github.com/mikhail5545/wasmforge/internal/runtime/abi/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tetratelabs/wazero"
)

func TestRegistryRegistersVersionedAndLegacyModules(t *testing.T) {
	ctx := context.Background()
	runtime := wazero.NewRuntime(ctx)
	t.Cleanup(func() { require.NoError(t, runtime.Close(ctx)) })

	repository := NewRegistry(true)
	require.NoError(t, repository.Register(ctx, runtime))
	assert.NotNil(t, runtime.Module(v1.ModuleName))
	assert.NotNil(t, runtime.Module(v1.LegacyModuleName))
	assert.True(t, repository.Supports(VersionV1))
}

func TestRegistryCanDisableLegacyAlias(t *testing.T) {
	ctx := context.Background()
	runtime := wazero.NewRuntime(ctx)
	t.Cleanup(func() { require.NoError(t, runtime.Close(ctx)) })

	require.NoError(t, NewRegistry(false).Register(ctx, runtime))
	assert.NotNil(t, runtime.Module(v1.ModuleName))
	assert.Nil(t, runtime.Module(v1.LegacyModuleName))
}
