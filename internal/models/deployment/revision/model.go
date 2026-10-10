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

package revision

import (
	"time"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/models/deployment"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type (
	Action     string
	OrderField string
)

const (
	ActionCreated            Action = "created"
	ActionUpdated            Action = "updated"
	ActionEnabled            Action = "enabled"
	ActionDisabled           Action = "disabled"
	ActionRolledBack         Action = "rolled_back"
	ActionDeleted            Action = "deleted"
	ActionRebuildCompensated Action = "rebuild_compensated"

	OrderFieldCreatedAt OrderField = "created_at"
	OrderFieldAction    OrderField = "action"
	OrderFieldNumber    OrderField = "number"
)

type DeploymentRevision struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	CreatedAt time.Time `json:"createdAt"`

	DeploymentID uuid.UUID  `gorm:"type:uuid;not null;index;uniqueIndex:idx_deployment_revision_number,priority:1" json:"deploymentId"`
	Number       uint64     `gorm:"not null;uniqueIndex:idx_deployment_revision_number,priority:2" json:"number"`
	Action       Action     `gorm:"type:varchar(32);not null;index" json:"action"`
	SourceID     *uuid.UUID `gorm:"type:uuid;index" json:"sourceId,omitempty"`

	// --- Core deployment fields ---

	AppID   uuid.UUID `gorm:"type:uuid;not null;index" json:"appId"`
	RouteID uuid.UUID `gorm:"type:uuid;not null;index" json:"routeId"`

	AppVersionID         *uuid.UUID `gorm:"type:uuid;index" json:"appVersionId,omitempty"`
	AppVersionConstraint string     `gorm:"type:varchar(64);not null;default:'*'" json:"appVersionConstraint"`

	ExecutionPhase deployment.ExecutionPhase `gorm:"type:varchar(32);not null" json:"executionPhase"`
	Order          int                       `gorm:"not null;default:0" json:"order"`
	FailurePolicy  deployment.FailurePolicy  `gorm:"type:varchar(32);not null;default:'fail_closed'" json:"failurePolicy"`

	ExecutionLimits *ExecutionLimits `gorm:"foreignKey:DeploymentRevisionID;references:ID;constraint:OnDelete:CASCADE" json:"executionLimits"`
	FailureResponse *FailureResponse `gorm:"foreignKey:DeploymentRevisionID;references:ID;constraint:OnDelete:CASCADE" json:"failureResponse"`

	Config  datatypes.JSON `gorm:"type:jsonb;default:'{}'" json:"config,omitempty"`
	Enabled bool           `gorm:"not null;default:false" json:"enabled"`
}

func (*DeploymentRevision) TableName() string { return "deployment_revisions" }

func (r *DeploymentRevision) BeforeCreate(_ *gorm.DB) (err error) {
	if r.ID == uuid.Nil {
		r.ID, err = uuid.NewV7()
	}
	return err
}

func FromDeployment(d *deployment.Deployment, action Action, sourceID *uuid.UUID) *DeploymentRevision {
	if d == nil {
		return nil
	}
	return &DeploymentRevision{
		DeploymentID:         d.ID,
		Action:               action,
		SourceID:             sourceID,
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

func (r *DeploymentRevision) Apply() *deployment.Deployment {
	if r == nil {
		return nil
	}
	return &deployment.Deployment{
		ID:                   r.DeploymentID,
		AppID:                r.AppID,
		RouteID:              r.RouteID,
		AppVersionID:         r.AppVersionID,
		AppVersionConstraint: r.AppVersionConstraint,
		ExecutionPhase:       r.ExecutionPhase,
		Order:                r.Order,
		FailurePolicy:        r.FailurePolicy,
		Config:               r.Config,
		Enabled:              r.Enabled,
	}
}

func (a Action) String() string {
	return string(a)
}

func (o OrderField) String() string {
	return string(o)
}
