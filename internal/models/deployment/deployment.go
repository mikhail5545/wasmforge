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
	"errors"
	"slices"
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
	OrderField     string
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

	OrderFieldCreatedAt      OrderField = "created_at"
	OrderFieldUpdatedAt      OrderField = "updated_at"
	OrderFieldEnabled        OrderField = "enabled"
	OrderFieldExecutionPhase OrderField = "execution_phase"
	OrderFieldFailurePolicy  OrderField = "failure_policy"
	OrderFieldOrder          OrderField = "order"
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

	// Version is used for optimistic locking. It is automatically incremented by GORM on each update.
	Version int64 `gorm:"not null;default:0" json:"-"`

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
		validation.Field(&d.Order, validation.Min(0), validation.When(
			appType == app.TypeApp, validation.In(0).Error("app deployment order must be zero"),
		)),
		validation.Field(&d.ExecutionPhase, validation.Required, validation.By(func(value any) error {
			phase, ok := value.(ExecutionPhase)
			if !ok || !slices.Contains(AllExecutionPhases, phase) {
				return errors.New("must be a valid value")
			}
			return nil
		}), validation.When(
			appType == app.TypeApp, validation.In(ExecutionPhaseTerminal).Error("app deployment execution phase must be terminal"),
		)),
		validation.Field(&d.FailurePolicy, validation.Required, validation.By(func(value any) error {
			policy, ok := value.(FailurePolicy)
			if !ok || !slices.Contains(AllFailurePolicies, policy) {
				return errors.New("must be a valid value")
			}
			return nil
		})),
	)
}

func (p ExecutionPhase) String() string {
	return string(p)
}

func (p FailurePolicy) String() string {
	return string(p)
}

func (o OrderField) String() string {
	return string(o)
}
