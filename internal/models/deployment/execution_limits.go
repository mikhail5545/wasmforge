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

package deployment

import (
	"time"

	validation "github.com/go-ozzo/ozzo-validation/v4"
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

func (l *ExecutionLimits) Validate() error {
	return validation.ValidateStruct(l,
		validation.Field(&l.MaxMemoryBytes, validation.Min(65536), validation.MultipleOf(65536)),
		validation.Field(&l.TimeoutMS, validation.Min(0)),
		validation.Field(&l.Fuel, validation.Min(0)),
		validation.Field(&l.MaxRequestBodyBytes, validation.Min(0)),
		validation.Field(&l.MaxResponseBodyBytes, validation.Min(0)),
		validation.Field(&l.MaxHostCalls, validation.Min(0)),
		validation.Field(&l.MaxConcurrency, validation.Min(0)),
	)
}
