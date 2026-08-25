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

package deployment

import (
	"time"

	"github.com/google/uuid"
)

type ExecutionLimits struct {
	DeploymentID uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`

	MaxMemoryBytes       *uint64 `json:"maxMemoryBytes,omitempty"`
	TimeoutMS            *uint64 `json:"timeoutMs,omitempty"`
	Fuel                 *uint64 `json:"fuel,omitempty"`
	MaxRequestBodyBytes  *uint64 `json:"maxRequestBodyBytes,omitempty"`
	MaxResponseBodyBytes *uint64 `json:"maxResponseBodyBytes,omitempty"`
	MaxHostCalls         *uint64 `json:"maxHostCalls,omitempty"`
	MaxConcurrency       *uint32 `json:"maxConcurrency,omitempty"`
}

func (*ExecutionLimits) TableName() string {
	return "deployment_execution_limits"
}
