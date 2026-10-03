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

package material

import (
	"time"

	"github.com/google/uuid"
	entrymodel "github.com/mikhail5545/wasmforge/internal/models/storage/crypto/entry"
	"github.com/mikhail5545/wasmforge/internal/storage/core"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type CryptoMaterialKind string

const (
	CryptoMaterialKindPublicCert  CryptoMaterialKind = "public_cert"
	CryptoMaterialKindKeyPair     CryptoMaterialKind = "key_pair"
	CryptoMaterialKindTrustBundle CryptoMaterialKind = "trust_bundle"
	CryptoMaterialKindCABundle    CryptoMaterialKind = "ca_bundle"
)

func (k CryptoMaterialKind) String() string {
	return string(k)
}

type CryptoMaterial struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`

	ProjectID uuid.UUID `gorm:"type:uuid;not null;index" json:"projectId"`
	// KeyID is a unique identifier for the CryptoMaterialKindKeyPair materials and can be used to reference the material in other parts of the system.
	KeyID *string            `gorm:"type:varchar(300);uniqueIndex" json:"keyId"`
	Name  string             `gorm:"type:varchar(300)" json:"name"`
	Kind  CryptoMaterialKind `gorm:"type:varchar(64);not null" json:"kind"`
	// StorageProvider indicates the storage provider used for this material (e.g., "local_fs", "s3").
	StorageProvider core.Provider `gorm:"type:varchar(32);not null" json:"storageProvider"`

	Encrypted          bool `gorm:"default:false" json:"encrypted"`
	HasPrivateMaterial bool `gorm:"default:false" json:"hasPrivateMaterial"`

	Entries []*entrymodel.CryptoMaterialEntry `gorm:"foreignKey:MaterialID;constraint:OnDelete:CASCADE" json:"entries,omitempty"`

	SummaryJSON datatypes.JSON `gorm:"type:jsonb;default:'{}'" json:"summaryJson,omitempty"`
}

func (*CryptoMaterial) TableName() string {
	return "crypto_materials"
}

func (m *CryptoMaterial) BeforeCreate(_ *gorm.DB) (err error) {
	if m.ID == uuid.Nil {
		m.ID, err = uuid.NewV7()
		if err != nil {
			return err
		}
	}
	return nil
}
