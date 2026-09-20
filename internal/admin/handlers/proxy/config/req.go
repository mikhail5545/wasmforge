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

package config

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	configservice "github.com/mikhail5545/wasmforge/internal/services/proxy/config"
	"github.com/mikhail5545/wasmforge/internal/util/patch"
)

type (
	UpdateRequest struct {
		ListenPort        patch.Optional[int]    `json:"listenPort"`
		ReadHeaderTimeout patch.Optional[int]    `json:"readHeaderTimeout"`
		TLSMaterialID     patch.Optional[string] `json:"tlsMaterialId"`
		TLSEnabled        patch.Optional[bool]   `json:"tlsEnabled"`
	}
)

func (r UpdateRequest) ToCommand() (configservice.UpdateCommand, error) {
	tlsMaterialID := patch.Optional[uuid.UUID]{
		Set:   r.TLSMaterialID.Set,
		Value: nil,
	}
	if r.TLSMaterialID.Set {
		if r.TLSMaterialID.Value != nil {
			parsed, err := uuid.Parse(*r.TLSMaterialID.Value)
			if err != nil {
				return configservice.UpdateCommand{}, echo.NewHTTPError(http.StatusBadRequest, "Invalid tlsMaterialId format")
			}
			tlsMaterialID.Value = &parsed
		}
	}
	return configservice.UpdateCommand{
		ListenPort:        r.ListenPort,
		ReadHeaderTimeout: r.ReadHeaderTimeout,
		TLSMaterialID:     tlsMaterialID,
		TLSEnabled:        r.TLSEnabled,
	}, nil
}
