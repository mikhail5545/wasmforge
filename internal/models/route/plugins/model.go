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

package plugins

import (
	"time"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/models/plugin"
	"gorm.io/gorm"
)

type RoutePlugin struct {
	ID        uuid.UUID `gorm:"primaryKey;type:uuid" json:"id"`
	CreatedAt time.Time `json:"created_at"`

	RouteID           uuid.UUID     `gorm:"type:uuid;not null;index;uniqueIndex:idx_route_plugins_route_execution_order" json:"route_id"`
	PluginID          uuid.UUID     `gorm:"type:uuid;not null;index" json:"plugin_id"`
	VersionConstraint string        `gorm:"type:varchar(128);not null;default:*" json:"version_constraint"`
	Plugin            plugin.Plugin `gorm:"foreignKey:PluginID;references:ID" json:"plugin"`

	ExecutionOrder        int     `gorm:"not null;uniqueIndex:idx_route_plugins_route_execution_order" json:"execution_order"`
	Config                *string `gorm:"type:jsonb" json:"config,omitempty"`
	ResolvedPluginVersion string  `gorm:"-" json:"resolved_plugin_version,omitempty"`
}

func (*RoutePlugin) TableName() string {
	return "route_plugins"
}

func (rp *RoutePlugin) BeforeCreate(_ *gorm.DB) (err error) {
	if rp.ID == uuid.Nil {
		rp.ID, err = uuid.NewV7()
		if err != nil {
			return err
		}
	}
	return nil
}
