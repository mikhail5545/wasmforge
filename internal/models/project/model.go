/*
 * Copyright (c) 2026. Mikhail Kulik
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU Affero General Public License as published
 * by the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU Affero General Public License for more details.
 *
 * You should have received a copy of the GNU Affero General Public License
 * along with this program.  If not, see <https://www.gnu.org/licenses/>.
 */

package project

import (
	"time"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/google/uuid"
	validationutil "github.com/mikhail5545/wasmforge/internal/util/validation"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type (
	Status     string
	OrderField string
)

const (
	StatusActive   Status = "active"
	StatusArchived Status = "archived"

	OrderFieldCreatedAt OrderField = "created_at"
	OrderFieldUpdatedAt OrderField = "updated_at"
	OrderFieldStatus    OrderField = "status"
	OrderFieldName      OrderField = "name"
)

type Project struct {
	ID        uuid.UUID      `gorm:"type:uuid;primaryKey" json:"id"`
	CreatedAt time.Time      `json:"createdAt"`
	UpdatedAt time.Time      `json:"updatedAt"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"deletedAt"`

	Name        string  `gorm:"type:varchar(128);not null" json:"name"`
	Slug        string  `gorm:"type:varchar(150);not null;uniqueIndex" json:"slug"`
	Description *string `gorm:"type:text" json:"description,omitempty"`
	Icon        *string `gorm:"type:varchar(256)" json:"icon,omitempty"`

	Version int64 `gorm:"default:0;not null" json:"-"`

	Status Status `gorm:"type:varchar(32);not null;default:'active'" json:"status"`

	Metadata datatypes.JSON `gorm:"type:jsonb;default:'{}'" json:"metadata,omitempty"`
}

func (*Project) TableName() string {
	return "projects"
}

func (p *Project) BeforeCreate(_ *gorm.DB) (err error) {
	if p.ID == uuid.Nil {
		p.ID, err = uuid.NewV7()
		if err != nil {
			return err
		}
	}
	return nil
}

func (s Status) String() string {
	return string(s)
}

func (p *Project) Validate() error {
	return validation.ValidateStruct(p,
		validation.Field(&p.Name, validation.Required, validation.Length(1, 128)),
		validation.Field(&p.Slug, validationutil.SlugRule(true)...),
		validation.Field(&p.Description, validation.Length(0, 3000)),
		validation.Field(&p.Icon, validation.Length(0, 256)),
	)
}

func (f OrderField) String() string {
	return string(f)
}
