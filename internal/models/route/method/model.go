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

package method

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type RouteMethod struct {
	ID        uuid.UUID `gorm:"primaryKey;type:uuid" json:"id"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`

	RouteID                uuid.UUID      `gorm:"type:uuid;not null;index;uniqueIndex:idx_route_method,priority:1" json:"routeId"`
	Method                 string         `gorm:"type:varchar(16);not null;index;uniqueIndex:idx_route_method,priority:2" json:"method"`
	MaxRequestPayloadBytes *int64         `json:"maxRequestPayloadBytes,omitempty"`
	RequestTimeoutMs       *int           `json:"requestTimeoutMs,omitempty"`
	ResponseTimeoutMs      *int           `json:"responseTimeoutMs,omitempty"`
	RateLimitPerMinute     *int           `json:"rateLimitPerMinute,omitempty"`
	RequireAuthentication  bool           `gorm:"default:false" json:"requireAuthentication"`
	AllowedAuthSchemes     datatypes.JSON `gorm:"type:jsonb" json:"allowedAuthSchemes,omitempty"`
	Metadata               datatypes.JSON `gorm:"type:jsonb" json:"metadata,omitempty"`
}

func (*RouteMethod) TableName() string {
	return "route_methods"
}

func (rm *RouteMethod) BeforeCreate(_ *gorm.DB) (err error) {
	if rm.ID == uuid.Nil {
		rm.ID, err = uuid.NewV7()
		if err != nil {
			return err
		}
	}
	return nil
}
