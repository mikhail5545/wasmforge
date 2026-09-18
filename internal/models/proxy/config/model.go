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

package config

import (
	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/google/uuid"
	materialmodel "github.com/mikhail5545/wasmforge/internal/models/storage/crypto/material"
	validationutil "github.com/mikhail5545/wasmforge/internal/util/validation"
)

type Config struct {
	ID         int `gorm:"primaryKey;autoIncrement" json:"-"`
	ListenPort int `gorm:"not null;default:9000" json:"listen_port"`

	ReadHeaderTimeout int `gorm:"not null;default:5" json:"read_header_timeout,omitempty"` // In seconds

	TLSEnabled    bool                          `gorm:"not null;default:false" json:"tls_enabled"`
	TLSMaterialID *uuid.UUID                    `gorm:"type:uuid;index" json:"tls_material_id,omitempty"`
	TLSMaterial   *materialmodel.CryptoMaterial `gorm:"foreignKey:TLSMaterialID;references:ID;constraint:OnDelete:SET NULL" json:"tls_material,omitempty"`
}

func (*Config) TableName() string {
	return "configs"
}

func NewDefault() *Config {
	return &Config{
		ListenPort:        9000,
		ReadHeaderTimeout: 5,
		TLSEnabled:        false,
	}
}

func (c *Config) Validate() error {
	return validation.ValidateStruct(c,
		validation.Field(&c.ReadHeaderTimeout, validation.Required, validation.Min(1)),
		validation.Field(&c.ListenPort, validation.Required, validation.Min(1), validation.Max(65535)),
		validation.Field(&c.TLSMaterialID, validation.By(validationutil.ValidateUUIDv7), validation.When(
			c.TLSEnabled, validation.Required,
		)),
	)
}
