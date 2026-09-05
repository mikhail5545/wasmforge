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

package entry

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type CryptoMaterialEntryType string

const (
	CryptoMaterialEntryTypeCertificate CryptoMaterialEntryType = "certificate"
	CryptoMaterialEntryTypePublicKey   CryptoMaterialEntryType = "public_key"
	CryptoMaterialEntryTypePrivateKey  CryptoMaterialEntryType = "private_key"
)

type CryptoMaterialEntry struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`

	ProjectID  uuid.UUID               `gorm:"type:uuid;not null;index;uniqueIndex:idx_material_entry_project_bucket_key,priority:1;uniqueIndex:idx_material_entry_project_sha256,priority:1" json:"projectId"`
	Bucket     string                  `gorm:"type:varchar(255);not null;uniqueIndex:idx_material_entry_project_bucket_key,priority:3" json:"bucket"`
	Key        string                  `gorm:"type:varchar(512);not null;uniqueIndex:idx_material_entry_project_bucket_key,priority:2" json:"key"`
	MaterialID uuid.UUID               `gorm:"type:uuid;not null" json:"materialId"`
	EntryType  CryptoMaterialEntryType `gorm:"not null" json:"entryType"`
	Position   int                     `gorm:"not null;default:0;check:position_non_neg,position >= 0" json:"position"`
	// The hexadecimal SHA256 hash of the material content. This is used to ensure that the same material is not stored multiple times for the same project.
	Sha256    string     `gorm:"type:char(64);not null;uniqueIndex:idx_material_entry_project_sha256,priority:2" json:"sha256"`
	Algorithm *string    `gorm:"type:varchar(128)" json:"algorithm,omitempty"`      // May be null for encrypted private keys
	Details   *string    `gorm:"type:varchar(256)" json:"details,omitempty"`        // May be null for encrypted private keys
	Subject   *string    `gorm:"type:varchar(256)" json:"subject,omitempty"`        // Only for certificates
	Issuer    *string    `gorm:"type:varchar(256)" json:"issuer,omitempty"`         // only for certificates
	SerialHex *string    `gorm:"type:varchar(512)" json:"serialHex,omitempty"`      // Only for certificates
	NotBefore *time.Time `gorm:"type:datetime;not null" json:"notBefore,omitempty"` // Only for certificates
	NotAfter  *time.Time `gorm:"type:datetime;not null" json:"notAfter,omitempty"`  // Only for certificates
	IsCA      bool       `gorm:"not null" json:"isCa"`                              // Only for certificates
	Checksum  string     `gorm:"type:varchar(128)" json:"checksum"`
	SizeBytes int64      `gorm:"default:0" json:"sizeBytes"`

	// Encryption (all null for non-private material)

	WrappedDEK                 *string        `gorm:"type:text" json:"-"`
	EncryptionNonce            *string        `gorm:"type:text" json:"-"`
	EncryptionAlgorithm        *string        `gorm:"type:varchar(64)" json:"-"`
	EncryptionProvider         *string        `gorm:"type:varchar(64)" json:"-"`
	EncryptionProviderMetadata datatypes.JSON `gorm:"type:jsonb" json:"-"`

	Metadata datatypes.JSON `gorm:"type:jsonb" json:"metadata,omitempty"`
}

func (*CryptoMaterialEntry) TableName() string {
	return "crypto_material_entries"
}

func (e *CryptoMaterialEntry) BeforeCreate(_ *gorm.DB) (err error) {
	if e.ID == uuid.Nil {
		e.ID, err = uuid.NewV7()
		if err != nil {
			return err
		}
	}
	return nil
}

func (t CryptoMaterialEntryType) String() string {
	return string(t)
}
