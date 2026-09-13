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
	"fmt"

	"github.com/mikhail5545/wasmforge/internal/runtime/abi/v1"
	"github.com/tetratelabs/wazero"
)

type Version string

const VersionV1 Version = "wasmforge:http/v1"

type Registry struct {
	legacyEnv bool
}

func NewRegistry(legacyEnv bool) *Registry { return &Registry{legacyEnv: legacyEnv} }

func (r *Registry) Register(ctx context.Context, runtime wazero.Runtime) error {
	if runtime == nil {
		return fmt.Errorf("WASM runtime is required")
	}
	if err := v1.Register(ctx, runtime, v1.ModuleName); err != nil {
		return fmt.Errorf("register ABI %s: %w", VersionV1, err)
	}
	if r.legacyEnv {
		if err := v1.Register(ctx, runtime, v1.LegacyModuleName); err != nil {
			return fmt.Errorf("register legacy ABI alias: %w", err)
		}
	}
	return nil
}

func (*Registry) Supports(version Version) bool { return version == VersionV1 }

func Detect(compiled wazero.CompiledModule) (Version, error) {
	if compiled == nil {
		return "", fmt.Errorf("compiled module is required")
	}
	for _, imported := range compiled.ImportedFunctions() {
		module, _, importedFunction := imported.Import()
		if !importedFunction {
			continue
		}
		switch module {
		case v1.ModuleName, v1.LegacyModuleName:
			return VersionV1, nil
		}
	}
	return "", fmt.Errorf("module does not import a supported WasmForge ABI")
}
