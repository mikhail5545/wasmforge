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

package object

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type (
	Status     string
	OrderField string
)

const (
	StatusUploaded   Status = "uploaded"
	StatusValidated  Status = "validated"
	StatusActive     Status = "active"
	StatusDeprecated Status = "deprecated"
	StatusFailed     Status = "failed"

	OrderFieldCreatedAt OrderField = "created_at"
	OrderFieldSizeBytes OrderField = "size_bytes"
	OrderFieldStatus    OrderField = "status"
)

func (s Status) String() string {
	return string(s)
}

func (f OrderField) String() string {
	return string(f)
}

type ArtifactObject struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	CreatedAt time.Time `json:"createdAt"`

	ProjectID uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:idx_artifact_object_project_bucket_key,priority:1;uniqueIndex:idx_artifact_object_project_checksum,priority:1" json:"projectId"`
	Bucket    string    `gorm:"type:varchar(255);not null;uniqueIndex:idx_artifact_object_project_bucket_key,priority:2" json:"bucket"`
	Key       string    `gorm:"type:varchar(1024);not null;uniqueIndex:idx_artifact_object_project_bucket_key,priority:3" json:"key"`
	Name      string    `gorm:"type:varchar(128);not null" json:"name"`

	Sha256    string `gorm:"type:varchar(128);not null;uniqueIndex:idx_artifact_object_project_checksum,priority:2" json:"sha256"`
	SizeBytes int64  `gorm:"default:0;not null" json:"sizeBytes"`

	Status Status `gorm:"type:varchar(32);not null;default:'uploaded'" json:"status"`

	// Metadata contains information about the WASM module, such as its entry point, exported functions, and other relevant details.
	// This field is stored as a JSONB column in the database.
	Metadata datatypes.JSON `gorm:"type:jsonb;default:'{}'" json:"metadata"`
}

func (*ArtifactObject) TableName() string {
	return "artifact_objects"
}

func (o *ArtifactObject) BeforeCreate(_ *gorm.DB) (err error) {
	if o.ID == uuid.Nil {
		o.ID, err = uuid.NewV7()
		if err != nil {
			return err
		}
	}
	return nil
}
