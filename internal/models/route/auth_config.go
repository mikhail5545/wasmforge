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
)

var SupportedAlgorithms = []string{
	"RS256", "RS384", "RS512",
	"PS256", "PS384", "PS512",
	"ES256", "ES384", "ES512",
	"EdDSA", "Ed25519",
}

type AuthConfig struct {
	RouteID   uuid.UUID `gorm:"primaryKey;type:uuid;not null" json:"routeId"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`

	Enabled        bool  `gorm:"default:false" json:"enabled"`
	IssueTokens    bool  `gorm:"default:false" json:"issueTokens"`
	ValidateTokens bool  `gorm:"default:false" json:"validateTokens"`
	Version        int64 `gorm:"default:0" json:"version"`

	Validation *AuthValidation `gorm:"foreignKey:RouteID,references:RouteID;constraint:OnDelete:CASCADE" json:"validation,omitempty"`
	Issuance   *AuthIssuance   `gorm:"foreignKey:RouteID,references:RouteID;constraint:OnDelete:CASCADE" json:"issuance,omitempty"`
}

func (*AuthConfig) TableName() string {
	return "route_auth_configs"
}
