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
	"github.com/google/uuid"
	"gorm.io/datatypes"
)

type Snapshot struct {
	AppID                uuid.UUID      `json:"appId"`
	RouteID              uuid.UUID      `json:"routeId"`
	AppVersionID         *uuid.UUID     `json:"appVersionId,omitempty"`
	AppVersionConstraint string         `json:"appVersionConstraint"`
	ExecutionPhase       ExecutionPhase `json:"executionPhase"`
	Order                int            `json:"order"`
	FailurePolicy        FailurePolicy  `json:"failurePolicy"`
	Config               datatypes.JSON `json:"config,omitempty"`
	Enabled              bool           `json:"enabled"`
}

func (d *Deployment) Snapshot() Snapshot {
	return Snapshot{
		AppID:                d.AppID,
		RouteID:              d.RouteID,
		AppVersionID:         d.AppVersionID,
		AppVersionConstraint: d.AppVersionConstraint,
		ExecutionPhase:       d.ExecutionPhase,
		Order:                d.Order,
		FailurePolicy:        d.FailurePolicy,
		Config:               d.Config,
		Enabled:              d.Enabled,
	}
}
