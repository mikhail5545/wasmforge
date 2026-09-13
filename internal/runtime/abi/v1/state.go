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

	"github.com/mikhail5545/wasmforge/internal/runtime/core"
	"go.uber.org/zap"
)

const (
	ModuleName       = "wasmforge_http_v1"
	LegacyModuleName = "env"
	Version          = "wasmforge:http/v1"

	StatusNotFound        uint32 = 0xffff_ffff
	StatusInvalidMemory   uint32 = 0xffff_fffe
	StatusInvalidArgument uint32 = 0xffff_fffd
)

type stateKey struct{}

type State struct {
	Context               core.Context
	Config                []byte
	Result                core.InvocationResult
	Logger                *zap.Logger
	MaxHostCalls          *uint64
	HostCalls             uint64
	HostCallLimitExceeded bool
}

func (s *State) BeginHostCall() bool {
	s.HostCalls++
	if s.MaxHostCalls != nil && s.HostCalls > *s.MaxHostCalls {
		s.HostCallLimitExceeded = true
		return false
	}
	return true
}

func WithState(ctx context.Context, state *State) context.Context {
	return context.WithValue(ctx, stateKey{}, state)
}

func FromContext(ctx context.Context) (*State, bool) {
	state, ok := ctx.Value(stateKey{}).(*State)
	return state, ok && state != nil
}

func (s *State) logger() *zap.Logger {
	if s.Logger == nil {
		return zap.NewNop()
	}
	return s.Logger
}
