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

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/models/app"
	validationutil "github.com/mikhail5545/wasmforge/internal/util/validation"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type (
	ExecutionPhase string
	FailurePolicy  string
)

const (
	ExecutionPhaseBeforeAuth     ExecutionPhase = "before_auth"
	ExecutionPhaseAfterAuth      ExecutionPhase = "after_auth"
	ExecutionPhaseBeforeUpstream ExecutionPhase = "before_upstream"
	ExecutionPhaseAfterUpstream  ExecutionPhase = "after_upstream"
	ExecutionPhaseOnError        ExecutionPhase = "on_error"
	ExecutionPhaseTerminal       ExecutionPhase = "terminal"

	FailurePolicyClosed           FailurePolicy = "fail_closed"
	FailurePolicyOpen             FailurePolicy = "fail_open"
	FailurePolicyReturnResponse   FailurePolicy = "return_response"
	FailurePolicyContinuePipeline FailurePolicy = "continue_pipeline"
)

var (
	AllExecutionPhases = []ExecutionPhase{
		ExecutionPhaseBeforeAuth,
		ExecutionPhaseAfterAuth,
		ExecutionPhaseBeforeUpstream,
		ExecutionPhaseAfterUpstream,
		ExecutionPhaseOnError,
		ExecutionPhaseTerminal,
	}

	AllFailurePolicies = []FailurePolicy{
		FailurePolicyClosed,
		FailurePolicyOpen,
		FailurePolicyReturnResponse,
		FailurePolicyContinuePipeline,
	}
)

type Deployment struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`

	AppID   uuid.UUID `gorm:"type:uuid;not null;index" json:"appId"`
	RouteID uuid.UUID `gorm:"type:uuid;not null;index;uniqueIndex:idx_deployments_route_phase_order,priority:1" json:"routeId"`

	AppVersionID         *uuid.UUID `gorm:"type:uuid;index" json:"appVersionId,omitempty"`
	AppVersionConstraint string     `gorm:"type:varchar(64);not null;default:'*'" json:"appVersionConstraint"`

	ExecutionPhase ExecutionPhase `gorm:"type:varchar(32);not null;index;uniqueIndex:idx_deployments_route_phase_order,priority:2" json:"executionPhase"`
	Order          int            `gorm:"not null;default:0;uniqueIndex:idx_deployments_route_phase_order,priority:3" json:"order"`
	FailurePolicy  FailurePolicy  `gorm:"type:varchar(32);not null;default:'fail_closed'" json:"failurePolicy"`

	ExecutionLimits *ExecutionLimits `gorm:"foreignKey:DeploymentID,references:ID;constraint:OnDelete:CASCADE" json:"executionLimits"`
	FailureResponse *FailureResponse `gorm:"foreignKey:DeploymentID,references:ID;constraint:OnDelete:CASCADE" json:"failureResponse"`

	Config  datatypes.JSON `gorm:"type:jsonb;default:'{}'" json:"config,omitempty"`
	Enabled bool           `gorm:"not null;default:false" json:"enabled"`
}

func (*Deployment) TableName() string {
	return "deployments"
}

func (d *Deployment) BeforeCreate(_ *gorm.DB) (err error) {
	if d.ID == uuid.Nil {
		d.ID, err = uuid.NewV7()
		if err != nil {
			return err
		}
	}
	return nil
}

func (d *Deployment) Validate(appType app.Type) error {
	return validation.ValidateStruct(d,
		validation.Field(&d.AppID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&d.RouteID, validation.Required, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&d.AppVersionConstraint, validation.Required, validation.By(validationutil.ValidateSemverConstraint)),
		validation.Field(&d.AppVersionID, validation.By(validationutil.ValidateUUIDv7)),
		validation.Field(&d.Order, validation.Required, validation.Min(0), validation.When(
			appType == app.TypeApp, validation.In(0).Error("app deployment order must be zero"),
		)),
		validation.Field(&d.ExecutionPhase, validation.Required, validation.In(AllExecutionPhases), validation.When(
			appType == app.TypeApp, validation.In(ExecutionPhaseTerminal).Error("app deployment execution phase must be terminal"),
		)),
		validation.Field(&d.FailurePolicy, validation.Required, validation.In(AllFailurePolicies)),
	)
}
