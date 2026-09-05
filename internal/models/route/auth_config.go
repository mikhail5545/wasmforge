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

package route

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

type KeyBackendType string

const (
	KeyBackendTypeDatabase KeyBackendType = "database"
	KeyBackendTypeJWKS     KeyBackendType = "jwks"
	KeyBackendTypeEnv      KeyBackendType = "env"
)

type AuthConfig struct {
	RouteID   uuid.UUID `gorm:"primaryKey;type:uuid;not null" json:"routeId"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`

	Enabled        bool `gorm:"default:false" json:"enabled"`
	ValidateTokens bool `gorm:"default:false" json:"validateTokens"`
	IssueTokens    bool `gorm:"default:false" json:"issueTokens"`

	KeyBackendType      KeyBackendType `gorm:"type:varchar(32);not null;default:database;check:key_backend_checker,key_backend_type IN ('database', 'jwks', 'env')" json:"keyBackendType"`
	JWKSUrl             string         `gorm:"type:text" json:"jwksUrl,omitempty"`
	JWKSCacheTTLSeconds *int           `json:"jwksCacheTtlSeconds,omitempty"`

	KeyID            string `gorm:"type:varchar(300)" json:"keyId,omitempty"`
	UpstreamHeader   string `gorm:"type:varchar(300)" json:"upstreamHeader,omitempty"`
	SigningAlgorithm string `gorm:"type:varchar(32)" json:"signingAlgorithm,omitempty"`
	EnvPrivateKeyVar string `gorm:"type:varchar(300)" json:"envPrivateKeyVar,omitempty"`
	EnvPublicKeyVar  string `gorm:"type:varchar(300)" json:"envPublicKeyVar,omitempty"`

	TenantID        string `gorm:"type:varchar(512)" json:"tenantId,omitempty"`
	TokenAudience   string `gorm:"type:varchar(512)" json:"tokenAudience,omitempty"`
	TokenIssuer     string `gorm:"type:varchar(512)" json:"tokenIssuer,omitempty"`
	TokenTTLSeconds int    `gorm:"default:3600" json:"tokenTtlSeconds"`

	ClaimsMapping     datatypes.JSON `gorm:"type:jsonb" json:"claimsMapping,omitempty"`
	RequiredClaims    datatypes.JSON `gorm:"type:jsonb" json:"requiredClaims,omitempty"`
	AllowedAlgorithms datatypes.JSON `gorm:"type:jsonb" json:"allowedAlgorithms,omitempty"`
	Metadata          datatypes.JSON `gorm:"type:jsonb" json:"metadata,omitempty"`
}

func (*AuthConfig) TableName() string {
	return "route_auth_configs"
}

type AuthConfigMetadata struct {
	EnvPublicKeyVar  string `json:"envPublicKeyVar"`
	EnvPrivateKeyVar string `json:"envPrivateKeyVar"`
	KeyID            string `json:"keyId"`
	UpstreamHeader   string `json:"upstreamHeader"`
	SigningAlgorithm string `json:"signingAlgorithm"`
}

type RequiredClaims struct {
	Claims []string `json:"claims"`
}

type AllowedAlgorithms struct {
	Algorithms []string `json:"algorithms"`
}

type ClaimsMapping struct {
	Mapping map[string]string `json:"mapping"`
}
