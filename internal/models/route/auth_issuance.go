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
	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database/sqltypes"
)

type AuthIssuanceBackend string

const (
	AuthIssuanceBackendDatabase AuthIssuanceBackend = "database"
	AuthIssuanceBackendAWSKMS   AuthIssuanceBackend = "aws_kms"
	AuthIssuanceBackendGCPKMS   AuthIssuanceBackend = "gcp_kms"
)

var SupportedAlgorithmsByBackend = map[AuthIssuanceBackend][]any{
	AuthIssuanceBackendGCPKMS:   {"RS256", "RS512", "PS256", "PS512", "ES256", "ES384", "Ed25519"},
	AuthIssuanceBackendAWSKMS:   {"RS256", "RS384", "RS512", "PS256", "PS384", "PS512", "ES256", "ES384", "ES512", "Ed25519", "EdDSA"},
	AuthIssuanceBackendDatabase: {"RS256", "RS384", "RS512", "PS256", "PS384", "PS512", "ES256", "ES384", "ES512", "Ed25519", "EdDSA"},
}

type AuthIssuance struct {
	RouteID uuid.UUID `gorm:"type:uuid;primaryKey" json:"routeId"`

	Backend AuthIssuanceBackend `gorm:"type:varchar(32);not null" json:"backend"`
	KeyID   string              `gorm:"type:varchar(300);not null;index" json:"keyId"`
	// For AWS KMS and GCP KMS backends, this field is required and should contain the reference to the provider key.
	ProviderKeyRef *string `gorm:"type:varchar(300)" json:"providerKeyRef,omitempty"`

	Algorithm     string               `gorm:"type:varchar(16);not null" json:"algorithm"`
	Issuer        string               `gorm:"type:varchar(300);not null" json:"issuer"`
	Audiences     sqltypes.StringSlice `gorm:"type:jsonb" json:"audiences,omitempty"`
	ClaimsMapping sqltypes.StringMap   `gorm:"type:jsonb" json:"claimsMapping,omitempty"`
	// UpstreamAuthHeaderOverride is an optional field that allows overriding the default Authorization header sent to the upstream service.
	// By default, the Authorization header is set to "Bearer <token>". If this field is provided, it will replace the default header with the specified value.
	UpstreamAuthHeaderOverride *string `gorm:"type:varchar(300)" json:"upstreamAuthHeaderOverride,omitempty"`
	TTL                        int     `gorm:"not null" json:"ttl"`
}

func (i *AuthIssuance) Validate() error {
	if i == nil {
		return nil
	}
	return validation.ValidateStruct(i,
		validation.Field(&i.Backend, validation.Required, validation.In(
			AuthIssuanceBackendDatabase,
			AuthIssuanceBackendAWSKMS,
			AuthIssuanceBackendGCPKMS,
		)),
		validation.Field(&i.KeyID, validation.Required, validation.Length(1, 300)),
		validation.Field(&i.ProviderKeyRef, validation.When(
			i.Backend == AuthIssuanceBackendAWSKMS || i.Backend == AuthIssuanceBackendGCPKMS,
			validation.Required,
		).Else(validation.Nil)),
		validation.Field(&i.Algorithm, validation.Required, validation.Length(1, 16), validation.In(SupportedAlgorithmsByBackend[i.Backend]...)),
		validation.Field(&i.Issuer, validation.Required, validation.Length(1, 300)),
		validation.Field(&i.Audiences, validation.Each(validation.Length(1, 300))),
		validation.Field(&i.ClaimsMapping, validation.Each(validation.Length(1, 300), validation.Length(1, 300))),
		validation.Field(&i.TTL, validation.Required, validation.Min(1), validation.Max(86400)),
	)
}

func (*AuthIssuance) TableName() string {
	return "route_auth_issuances"
}

func (b AuthIssuanceBackend) String() string {
	return string(b)
}
