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
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/mikhail5545/wasmforge/internal/runtime/core"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"go.uber.org/zap"
)

func Register(ctx context.Context, runtime wazero.Runtime, moduleName string) error {
	_, err := runtime.NewHostModuleBuilder(moduleName).
		NewFunctionBuilder().WithFunc(getHeader).Export("host_get_header").
		NewFunctionBuilder().WithFunc(getMethod).Export("host_get_method").
		NewFunctionBuilder().WithFunc(getPath).Export("host_get_path").
		NewFunctionBuilder().WithFunc(getQueryParam).Export("host_get_query_param").
		NewFunctionBuilder().WithFunc(getRawQuery).Export("host_get_raw_query").
		NewFunctionBuilder().WithFunc(setHeader).Export("host_set_header").
		NewFunctionBuilder().WithFunc(sendResponse).Export("host_send_response").
		NewFunctionBuilder().WithFunc(logMessage).Export("host_log").
		NewFunctionBuilder().WithFunc(getConfig).Export("host_get_json_config").
		NewFunctionBuilder().WithFunc(authenticated).Export("host_auth_is_authenticated").
		NewFunctionBuilder().WithFunc(authSubject).Export("host_auth_subject").
		NewFunctionBuilder().WithFunc(authClaim).Export("host_auth_claim").
		Instantiate(ctx)
	return err
}

func getHeader(ctx context.Context, mod api.Module, keyPtr, keyLen, outPtr, outLen uint32) uint32 {
	state, ok := FromContext(ctx)
	if !ok || state.Context.Request == nil {
		return StatusNotFound
	}
	if !state.BeginHostCall() {
		return StatusInvalidArgument
	}
	key, status := readString(mod, keyPtr, keyLen)
	if status != 0 {
		return status
	}
	values := state.Context.Request.Header[http.CanonicalHeaderKey(key)]
	if len(values) == 0 {
		return StatusNotFound
	}
	return writeBytes(mod, outPtr, outLen, []byte(values[0]))
}

func getMethod(ctx context.Context, mod api.Module, ptr, size uint32) uint32 {
	state, ok := FromContext(ctx)
	if !ok || state.Context.Request == nil {
		return StatusNotFound
	}
	if !state.BeginHostCall() {
		return StatusInvalidArgument
	}
	return writeBytes(mod, ptr, size, []byte(state.Context.Request.Method))
}

func getPath(ctx context.Context, mod api.Module, ptr, size uint32) uint32 {
	state, ok := FromContext(ctx)
	if !ok || state.Context.Request == nil {
		return StatusNotFound
	}
	if !state.BeginHostCall() {
		return StatusInvalidArgument
	}
	return writeBytes(mod, ptr, size, []byte(state.Context.Request.Path))
}

func getRawQuery(ctx context.Context, mod api.Module, ptr, size uint32) uint32 {
	state, ok := FromContext(ctx)
	if !ok || state.Context.Request == nil {
		return StatusNotFound
	}
	if !state.BeginHostCall() {
		return StatusInvalidArgument
	}
	return writeBytes(mod, ptr, size, []byte(state.Context.Request.RawQuery))
}

func getQueryParam(ctx context.Context, mod api.Module, keyPtr, keyLen, outPtr, outLen uint32) uint32 {
	state, ok := FromContext(ctx)
	if !ok || state.Context.Request == nil {
		return StatusNotFound
	}
	if !state.BeginHostCall() {
		return StatusInvalidArgument
	}
	key, status := readString(mod, keyPtr, keyLen)
	if status != 0 {
		return status
	}
	values, err := url.ParseQuery(state.Context.Request.RawQuery)
	if err != nil {
		return StatusInvalidArgument
	}
	value := values.Get(key)
	if value == "" {
		return StatusNotFound
	}
	return writeBytes(mod, outPtr, outLen, []byte(value))
}

func setHeader(ctx context.Context, mod api.Module, keyPtr, keyLen, valuePtr, valueLen uint32) {
	state, ok := FromContext(ctx)
	if !ok || state.Context.Request == nil {
		return
	}
	if !state.BeginHostCall() {
		return
	}
	key, status := readString(mod, keyPtr, keyLen)
	if status != 0 {
		return
	}
	value, status := readString(mod, valuePtr, valueLen)
	if status != 0 {
		return
	}
	if state.Context.Request.Header == nil {
		state.Context.Request.Header = make(map[string][]string)
	}
	state.Context.Request.Header[http.CanonicalHeaderKey(key)] = []string{value}
}

func sendResponse(ctx context.Context, mod api.Module, status, bodyPtr, bodyLen uint32) {
	state, ok := FromContext(ctx)
	if !ok || status < 100 || status > 599 {
		return
	}
	if !state.BeginHostCall() {
		return
	}
	body, valid := mod.Memory().Read(bodyPtr, bodyLen)
	if !valid {
		return
	}
	statusCode := int(status)
	copied := append([]byte(nil), body...)
	state.Result.Outcome = core.OutcomeRespond
	state.Result.ResponsePatch = &core.ResponsePatch{StatusCode: &statusCode, Body: &copied}
}

func getConfig(ctx context.Context, mod api.Module, ptr, size uint32) uint32 {
	state, ok := FromContext(ctx)
	if !ok || state.Config == nil {
		return StatusNotFound
	}
	if !state.BeginHostCall() {
		return StatusInvalidArgument
	}
	return writeBytes(mod, ptr, size, state.Config)
}

func authenticated(ctx context.Context, _ api.Module) uint32 {
	state, ok := FromContext(ctx)
	if ok && !state.BeginHostCall() {
		return 0
	}
	if ok && state.Context.Auth != nil && state.Context.Auth.IsAuthenticated {
		return 1
	}
	return 0
}

func authSubject(ctx context.Context, mod api.Module, ptr, size uint32) uint32 {
	state, ok := FromContext(ctx)
	if !ok || state.Context.Auth == nil || state.Context.Auth.Subject == "" {
		return StatusNotFound
	}
	if !state.BeginHostCall() {
		return StatusInvalidArgument
	}
	return writeBytes(mod, ptr, size, []byte(state.Context.Auth.Subject))
}

func authClaim(ctx context.Context, mod api.Module, keyPtr, keyLen, outPtr, outLen uint32) uint32 {
	state, ok := FromContext(ctx)
	if !ok || state.Context.Auth == nil || state.Context.Auth.Token == nil {
		return StatusNotFound
	}
	if !state.BeginHostCall() {
		return StatusInvalidArgument
	}
	key, status := readString(mod, keyPtr, keyLen)
	if status != 0 {
		return status
	}
	claim, exists := state.Context.Auth.Token.Claims[key]
	if !exists {
		return StatusNotFound
	}
	var value string
	if text, ok := claim.(string); ok {
		value = text
	} else if raw, err := json.Marshal(claim); err == nil {
		value = string(raw)
	} else {
		value = fmt.Sprint(claim)
	}
	return writeBytes(mod, outPtr, outLen, []byte(value))
}

func logMessage(ctx context.Context, mod api.Module, level, ptr, size uint32) {
	state, ok := FromContext(ctx)
	if !ok {
		return
	}
	if !state.BeginHostCall() {
		return
	}
	message, status := readString(mod, ptr, size)
	if status != 0 {
		return
	}
	logger := state.logger()
	switch level {
	case 0:
		logger.Debug(message)
	case 1:
		logger.Info(message)
	case 2:
		logger.Warn(message)
	case 3:
		logger.Error(message)
	default:
		logger.Info(message, zap.Uint32("guest_level", level))
	}
}

func readString(mod api.Module, ptr, size uint32) (string, uint32) {
	value, ok := mod.Memory().Read(ptr, size)
	if !ok {
		return "", StatusInvalidMemory
	}
	return string(value), 0
}

func writeBytes(mod api.Module, ptr, capacity uint32, value []byte) uint32 {
	size := min(uint32(len(value)), capacity)
	if !mod.Memory().Write(ptr, value[:size]) {
		return StatusInvalidMemory
	}
	return size
}
