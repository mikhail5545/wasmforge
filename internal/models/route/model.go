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

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/go-ozzo/ozzo-validation/v4/is"
	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/models/route/method"
	validationutil "github.com/mikhail5545/wasmforge/internal/util/validation"
	"gorm.io/gorm"
)

type OrderField string

const (
	OrderFieldCreatedAt OrderField = "created_at"
	OrderFieldUpdatedAt OrderField = "updated_at"
	OrderFieldPath      OrderField = "path"
	OrderFieldTargetURL OrderField = "target_url"
	OrderFieldEnabled   OrderField = "enabled"
)

type Route struct {
	ID        uuid.UUID `gorm:"primaryKey;type:uuid" json:"id"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`

	// Version is used only for optimistic locking.
	// It is automatically incremented by GORM on each update.
	Version int64 `gorm:"default:1" json:"-"`

	Path      string `gorm:"type:varchar(512);uniqueIndex;not null" json:"path"`
	TargetURL string `gorm:"type:varchar(512)" json:"targetUrl"`

	Enabled               bool `gorm:"default:false" json:"enabled"`
	IdleConnTimeout       int  `json:"idleConnTimeout"`
	TLSHandshakeTimeout   int  `json:"tlsHandshakeTimeout"`
	ExpectContinueTimeout int  `json:"expectContinueTimeout"`
	MaxIdleCons           *int `json:"maxIdleCons,omitempty"`
	MaxIdleConsPerHost    *int `json:"maxIdleConsPerHost,omitempty"`
	MaxConsPerHost        *int `json:"maxConsPerHost,omitempty"`
	ResponseHeaderTimeout *int `json:"responseHeaderTimeout"`

	Methods    []*method.RouteMethod `gorm:"foreignKey:RouteID;constraint:OnDelete:CASCADE" json:"methods,omitempty"`
	AuthConfig *AuthConfig           `gorm:"foreignKey:RouteID;constraint:OnDelete:CASCADE" json:"authConfig,omitempty"`
}

func (*Route) TableName() string {
	return "routes"
}

func (r *Route) BeforeCreate(_ *gorm.DB) (err error) {
	if r.ID == uuid.Nil {
		r.ID, err = uuid.NewV7()
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *Route) Validate() error {
	return validation.ValidateStruct(r,
		validation.Field(&r.Path, validationutil.PathRule(true)...),
		validation.Field(&r.TargetURL, validation.Required, is.URL),
		validation.Field(&r.IdleConnTimeout, validation.Min(0)),
		validation.Field(&r.ExpectContinueTimeout, validation.Min(0)),
		validation.Field(&r.TLSHandshakeTimeout, validation.Min(0)),
		validation.Field(&r.MaxIdleCons, validation.NilOrNotEmpty, validation.Min(1)),
		validation.Field(&r.MaxIdleConsPerHost, validation.NilOrNotEmpty, validation.Min(1)),
		validation.Field(&r.MaxConsPerHost, validation.NilOrNotEmpty, validation.Min(1)),
		validation.Field(&r.ResponseHeaderTimeout, validation.NilOrNotEmpty, validation.Min(0)),
	)
}

func (f OrderField) String() string {
	return string(f)
}
