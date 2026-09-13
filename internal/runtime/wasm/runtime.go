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
	"context"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/runtime/abi"
	abiv1 "github.com/mikhail5545/wasmforge/internal/runtime/abi/v1"
	"github.com/mikhail5545/wasmforge/internal/runtime/core"
	"github.com/mikhail5545/wasmforge/internal/storage/artifacts"
	storagecore "github.com/mikhail5545/wasmforge/internal/storage/core"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"go.uber.org/zap"
)

type HostServices struct{}

type Config struct {
	EnableLegacyEnv bool
}

type Runtime struct {
	rt       wazero.Runtime
	provider artifacts.Provider
	registry *abi.Registry
	cache    *compiledCache
	logger   *zap.Logger
	closeMu  sync.Mutex
	closed   bool
}

func New(ctx context.Context, provider artifacts.Provider, cfg Config, logger *zap.Logger) (*Runtime, error) {
	if provider == nil {
		return nil, errors.New("artifact provider is required")
	}
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithCloseOnContextDone(true))
	registry := abi.NewRegistry(cfg.EnableLegacyEnv)
	if err := registry.Register(ctx, rt); err != nil {
		_ = rt.Close(ctx)
		return nil, err
	}
	return &Runtime{rt: rt,
		provider: provider,
		registry: registry,
		cache:    newCompiledCache(),
		logger:   logger.Named("wasm-runtime"),
	}, nil
}

func (r *Runtime) CompileModule(ctx context.Context, wasm []byte) (wazero.CompiledModule, error) {
	return r.rt.CompileModule(ctx, wasm)
}

func (r *Runtime) Invoke(ctx context.Context, request core.InvocationRequest) (core.InvocationResult, error) {
	if err := validateInvocation(request); err != nil {
		return core.InvocationResult{}, err
	}
	loaded, compiled, err := r.loadCompiled(ctx, request.Ref)
	if err != nil {
		return core.InvocationResult{}, err
	}
	defer closeLoaded(loaded)
	if request.Limits.Fuel != nil && *request.Limits.Fuel > 0 {
		return core.InvocationResult{}, errors.New("fuel limits are not supported by the wazero engine")
	}
	if err := validateMemoryLimit(compiled, request.Limits.MaxMemoryBytes); err != nil {
		return core.InvocationResult{}, err
	}
	version := abi.Version(loaded.ArtifactObject.Metadata.ABI)
	if !r.registry.Supports(version) {
		return core.InvocationResult{}, fmt.Errorf("unsupported artifact ABI %q", version)
	}

	instanceName := "invocation-" + uuid.NewString()
	instance, err := r.rt.InstantiateModule(ctx, compiled, wazero.NewModuleConfig().WithName(instanceName))
	if err != nil {
		return core.InvocationResult{}, fmt.Errorf("instantiate module: %w", err)
	}
	defer func() {
		if err := instance.Close(ctx); err != nil {
			r.logger.Warn("failed to close module instance", zap.Error(err))
		}
	}()

	state := &abiv1.State{
		Context:      request.Context,
		Config:       append([]byte(nil), request.Config...),
		Logger:       r.logger,
		Result:       core.InvocationResult{Outcome: core.OutcomeContinue},
		MaxHostCalls: request.Limits.MaxHostCalls,
	}
	callCtx := abiv1.WithState(ctx, state)
	entrypoint, err := resolveEntrypoint(instance, request.ExecutionMode, request.ExecutionPhase)
	if err != nil {
		return core.InvocationResult{}, err
	}
	if _, err := entrypoint.Call(callCtx); err != nil {
		return core.InvocationResult{}, fmt.Errorf("call module entrypoint: %w", err)
	}
	if state.HostCallLimitExceeded {
		return core.InvocationResult{}, fmt.Errorf("host call limit exceeded: maximum is %d", state.MaxHostCalls)
	}
	return state.Result, nil
}

func validateMemoryLimit(compiled wazero.CompiledModule, limit *uint64) error {
	if limit == nil || *limit == 0 {
		return nil
	}
	maxPages := *limit / 65536
	for name, memory := range compiled.ExportedMemories() {
		if err := validateMemoryDefinition(name, memory, maxPages, *limit); err != nil {
			return err
		}
	}
	for _, memory := range compiled.ImportedMemories() {
		moduleName, name, _ := memory.Import()
		if err := validateMemoryDefinition(moduleName+"."+name, memory, maxPages, *limit); err != nil {
			return err
		}
	}
	return nil
}

func validateMemoryDefinition(name string, memory api.MemoryDefinition, maxPages, limit uint64) error {
	minP := uint64(memory.Min())
	maxP, encoded := memory.Max()
	if minP > maxPages {
		return fmt.Errorf("memory %q requires %d bytes, limit is %d", name, minP*65536, limit)
	}
	if !encoded || uint64(maxP) > maxPages {
		return fmt.Errorf("memory %q must declare a maximum no greater than %d pages", name, maxPages)
	}
	return nil
}

func (r *Runtime) Preload(ctx context.Context, ref core.ModuleRef) error {
	loaded, _, err := r.loadCompiled(ctx, ref)
	closeLoaded(loaded)
	return err
}

func (r *Runtime) Evict(ctx context.Context, ref core.ModuleRef) error {
	loaded, err := r.loadArtifact(ctx, ref)
	if err != nil {
		return err
	}
	defer closeLoaded(loaded)
	return r.cache.remove(ctx, cacheKey(loaded.Ref))
}

func (r *Runtime) Close(ctx context.Context) error {
	r.closeMu.Lock()
	defer r.closeMu.Unlock()
	if r.closed {
		return nil
	}
	r.closed = true
	cacheErr := r.cache.close(ctx)
	runtimeErr := r.rt.Close(ctx)
	return errors.Join(cacheErr, runtimeErr)
}

func (r *Runtime) loadCompiled(ctx context.Context, ref core.ModuleRef) (artifacts.LoadedArtifactObject, wazero.CompiledModule, error) {
	loaded, err := r.loadArtifact(ctx, ref)
	if err != nil {
		return loaded, nil, err
	}
	key := cacheKey(loaded.Ref)
	if compiled, ok := r.cache.get(key); ok {
		return loaded, compiled, nil
	}
	wasm, err := io.ReadAll(loaded.R)
	if err != nil {
		closeLoaded(loaded)
		return artifacts.LoadedArtifactObject{}, nil, fmt.Errorf("read artifact: %w", err)
	}
	compiled, err := r.rt.CompileModule(ctx, wasm)
	if err != nil {
		closeLoaded(loaded)
		return artifacts.LoadedArtifactObject{}, nil, fmt.Errorf("compile artifact: %w", err)
	}
	selected := r.cache.putIfAbsent(key, compiled)
	if selected != compiled {
		_ = compiled.Close(ctx)
	}
	return loaded, selected, nil
}

func (r *Runtime) loadArtifact(ctx context.Context, ref core.ModuleRef) (artifacts.LoadedArtifactObject, error) {
	return r.provider.LoadArtifact(ctx, artifacts.LoadOptions{
		ID:  ref.ID,
		Ref: ref.Ref,
	})
}

func validateInvocation(request core.InvocationRequest) error {
	if request.ExecutionMode != core.ExecutionModePlugin && request.ExecutionMode != core.ExecutionModeApp {
		return fmt.Errorf("invalid execution mode %q", request.ExecutionMode)
	}
	return nil
}

func cacheKey(ref storagecore.ObjectRef) string { return ref.Bucket.String() + ":" + ref.Key }

func closeLoaded(loaded artifacts.LoadedArtifactObject) {
	if loaded.R != nil {
		_ = loaded.R.Close()
	}
}
