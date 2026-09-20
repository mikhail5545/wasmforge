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

package app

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
	Type       string
	OrderField string
)

const (
	StatusActive   Status = "active"
	StatusArchived Status = "archived"

	TypePlugin Type = "plugin"
	TypeApp    Type = "app"

	OrderFieldCreatedAt OrderField = "created_at"
	OrderFieldUpdatedAt OrderField = "updated_at"
	OrderFieldStatus    OrderField = "status"
	OrderFieldType      OrderField = "type"
	OrderFieldName      OrderField = "name"
)

type App struct {
	ID        uuid.UUID      `gorm:"type:uuid;primaryKey" json:"id"`
	CreatedAt time.Time      `json:"createdAt"`
	UpdatedAt time.Time      `json:"updatedAt"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"deletedAt"`

	// Version is used for optimistic locking. It is automatically incremented by GORM on each update.
	Version int64 `gorm:"not null;default:0" json:"-"`

	Name        string  `gorm:"type:varchar(128);not null" json:"name"`
	Slug        string  `gorm:"type:varchar(128);not null;uniqueIndex:idx_apps_project_slug,priority:2" json:"slug"`
	Description *string `gorm:"type:text" json:"description,omitempty"`
	Icon        *string `gorm:"type:varchar(256)" json:"icon,omitempty"`

	ProjectID uuid.UUID `gorm:"type:uuid;not null;index;uniqueIndex:idx_apps_project_slug,priority:1" json:"projectId"`

	Status Status `gorm:"type:varchar(32);not null;default:'active'" json:"status"`
	Type   Type   `gorm:"type:varchar(32);not null;default:'plugin'" json:"type"`

	Metadata datatypes.JSON `gorm:"type:jsonb" json:"metadata,omitempty"`
}

func (*App) TableName() string {
	return "apps"
}

func (a *App) BeforeCreate(_ *gorm.DB) (err error) {
	if a.ID == uuid.Nil {
		a.ID, err = uuid.NewV7()
		if err != nil {
			return err
		}
	}
	return nil
}

func (a *App) Validate() error {
	return validation.ValidateStruct(a,
		validation.Field(&a.Name, validation.Required, validation.Length(1, 128)),
		validation.Field(&a.Slug, validationutil.SlugRule(true)...),
		validation.Field(&a.Description, validation.Length(0, 3000)),
		validation.Field(&a.Icon, validation.Length(0, 256)),
		validation.Field(&a.Type, validation.In(TypePlugin, TypeApp)),
	)
}

func (s Status) String() string {
	return string(s)
}

func (t Type) String() string {
	return string(t)
}

func (o OrderField) String() string {
	return string(o)
}
