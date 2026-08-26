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

package revision

import (
	"time"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/models/deployment"
)

type ExecutionLimits struct {
	DeploymentRevisionID uuid.UUID `gorm:"type:uuid;primaryKey" json:"deploymentRevisionID"`
	CreatedAt            time.Time `json:"createdAt"`

	MaxMemoryBytes       *uint64 `json:"maxMemoryBytes,omitempty"`
	TimeoutMS            *uint64 `json:"timeoutMs,omitempty"`
	Fuel                 *uint64 `json:"fuel,omitempty"`
	MaxRequestBodyBytes  *uint64 `json:"maxRequestBodyBytes,omitempty"`
	MaxResponseBodyBytes *uint64 `json:"maxResponseBodyBytes,omitempty"`
	MaxHostCalls         *uint64 `json:"maxHostCalls,omitempty"`
	MaxConcurrency       *uint32 `json:"maxConcurrency,omitempty"`
}

func (*ExecutionLimits) TableName() string {
	return "deployment_revisions_execution_limits"
}

func ExecutionLimitsFromDeploymentLimits(l *deployment.ExecutionLimits, revisionID uuid.UUID) *ExecutionLimits {
	if l == nil {
		return nil
	}

	return &ExecutionLimits{
		DeploymentRevisionID: revisionID,
		MaxMemoryBytes:       l.MaxMemoryBytes,
		TimeoutMS:            l.TimeoutMS,
		Fuel:                 l.Fuel,
		MaxRequestBodyBytes:  l.MaxRequestBodyBytes,
		MaxResponseBodyBytes: l.MaxResponseBodyBytes,
		MaxHostCalls:         l.MaxHostCalls,
		MaxConcurrency:       l.MaxConcurrency,
	}
}

func (l *ExecutionLimits) Apply() *deployment.ExecutionLimits {
	if l == nil {
		return nil
	}
	return &deployment.ExecutionLimits{
		MaxMemoryBytes:       l.MaxMemoryBytes,
		TimeoutMS:            l.TimeoutMS,
		Fuel:                 l.Fuel,
		MaxRequestBodyBytes:  l.MaxRequestBodyBytes,
		MaxResponseBodyBytes: l.MaxResponseBodyBytes,
		MaxHostCalls:         l.MaxHostCalls,
		MaxConcurrency:       l.MaxConcurrency,
	}
}
