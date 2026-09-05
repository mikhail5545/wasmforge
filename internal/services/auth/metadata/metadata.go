/*
 * Copyright (c) 2026. Mikhail Kulik.
 *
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

package metadata

import (
	"encoding/json"
	"fmt"
	"strings"

	routemodel "github.com/mikhail5545/wasmforge/internal/models/route"
	materialmodel "github.com/mikhail5545/wasmforge/internal/models/storage/crypto/material"
)

const (
	EnvPublicKeyVar  = "env_public_key_var"
	EnvPrivateKeyVar = "env_private_key_var"
	EnvKeyID         = "env_key_id"
	UpstreamHeader   = "upstream_auth_header"
	Primary          = "primary"
)

type ConfigMetadata struct {
	EnvPublicKeyVar  string `json:"envPublicKeyVar,omitempty"`
	EnvPrivateKeyVar string `json:"envPrivateKeyVar,omitempty"`
	EnvKeyID         string `json:"envKeyId,omitempty"`
	UpstreamHeader   string `json:"upstreamAuthHeader,omitempty"`
}

type KeyMetadata struct {
	Primary bool `json:"primary,omitempty"`
}

func ParseConfigMetadata(cfg *routemodel.AuthConfig) (*ConfigMetadata, error) {
	if cfg == nil || len(cfg.Metadata) == 0 {
		return &ConfigMetadata{}, nil
	}

	var metadata ConfigMetadata
	if err := json.Unmarshal(cfg.Metadata, &metadata); err != nil {
		return nil, fmt.Errorf("failed to parse auth config metadata: %w", err)
	}
	return &metadata, nil
}

func ParseKeyMetadata(material *materialmodel.CryptoMaterial) (*KeyMetadata, error) {
	if material == nil || len(material.M) {
		return &KeyMetadata{}, nil
	}

	var metadata KeyMetadata
	if err := json.Unmarshal([]byte(material.Metadata), &metadata); err != nil {
		return nil, fmt.Errorf("failed to parse key metadata: %w", err)
	}
	return &metadata, nil
}

func MarshalJSON(value any) (string, error) {
	if value == nil {
		return "", nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func UpstreamAuthHeader(cfg *routemodel.AuthConfig) string {
	metadata, err := ParseConfigMetadata(cfg)
	if err != nil || strings.TrimSpace(metadata.UpstreamHeader) == "" {
		return "Authorization"
	}
	return metadata.UpstreamHeader
}
