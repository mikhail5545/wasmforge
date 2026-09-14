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

package stats

import (
	"errors"
	"time"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/google/uuid"
	statsmodel "github.com/mikhail5545/wasmforge/internal/models/proxy/stats"
	validationutil "github.com/mikhail5545/wasmforge/internal/util/validation"
)

type (
	OverviewCommand struct {
		From         *time.Time
		To           *time.Time
		Scope        statsmodel.Scope
		RouteID      *uuid.UUID
		AppID        *uuid.UUID
		ProjectID    *uuid.UUID
		DeploymentID *uuid.UUID
	}

	RoutesCommand struct {
		From  *time.Time
		To    *time.Time
		Limit *int
	}

	RouteSummaryCommand struct {
		RoutePath string
		From      *time.Time
		To        *time.Time
	}

	TimeseriesCommand struct {
		From          *time.Time
		To            *time.Time
		Scope         statsmodel.Scope
		RouteID       *uuid.UUID
		AppID         *uuid.UUID
		ProjectID     *uuid.UUID
		DeploymentID  *uuid.UUID
		BucketSeconds *int
	}
)

func (c OverviewCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.From, validation.By(validateWindowStart(c.To))),
		validation.Field(&c.To, validation.By(validateWindowEnd(c.From))),
		validation.Field(&c.Scope, validation.Required, validation.In(
			statsmodel.ScopeOverall,
			statsmodel.ScopeApp,
			statsmodel.ScopeDeployment,
			statsmodel.ScopeProject,
			statsmodel.ScopeRoute,
		)),
		validation.Field(&c.RouteID, validation.By(validationutil.ValidateUUIDv7), validation.When(
			c.Scope == statsmodel.ScopeRoute,
			validation.Required,
		)),
		validation.Field(&c.ProjectID, validation.By(validationutil.ValidateUUIDv7), validation.When(
			c.Scope == statsmodel.ScopeProject,
			validation.Required,
		)),
		validation.Field(&c.DeploymentID, validation.By(validationutil.ValidateUUIDv7), validation.When(
			c.Scope == statsmodel.ScopeDeployment,
			validation.Required,
		)),
		validation.Field(&c.AppID, validation.By(validationutil.ValidateUUIDv7), validation.When(
			c.Scope == statsmodel.ScopeApp,
			validation.Required,
		)),
	)
}

func (c RoutesCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.Limit, validation.NilOrNotEmpty, validation.Min(1), validation.Max(200)),
		validation.Field(&c.From, validation.By(validateWindowStart(c.To))),
		validation.Field(&c.To, validation.By(validateWindowEnd(c.From))),
	)
}

func (c RouteSummaryCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.RoutePath, validationutil.PathRule(true)...),
		validation.Field(&c.From, validation.By(validateWindowStart(c.To))),
		validation.Field(&c.To, validation.By(validateWindowEnd(c.From))),
	)
}

func (c TimeseriesCommand) Validate() error {
	return validation.ValidateStruct(&c,
		validation.Field(&c.From, validation.By(validateWindowStart(c.To))),
		validation.Field(&c.To, validation.By(validateWindowEnd(c.From))),
		validation.Field(&c.Scope, validation.Required, validation.In(
			statsmodel.ScopeOverall,
			statsmodel.ScopeApp,
			statsmodel.ScopeDeployment,
			statsmodel.ScopeProject,
			statsmodel.ScopeRoute,
		)),
		validation.Field(&c.RouteID, validation.By(validationutil.ValidateUUIDv7), validation.When(
			c.Scope == statsmodel.ScopeRoute,
			validation.Required,
		)),
		validation.Field(&c.ProjectID, validation.By(validationutil.ValidateUUIDv7), validation.When(
			c.Scope == statsmodel.ScopeProject,
			validation.Required,
		)),
		validation.Field(&c.DeploymentID, validation.By(validationutil.ValidateUUIDv7), validation.When(
			c.Scope == statsmodel.ScopeDeployment,
			validation.Required,
		)),
		validation.Field(&c.AppID, validation.By(validationutil.ValidateUUIDv7), validation.When(
			c.Scope == statsmodel.ScopeApp,
			validation.Required,
		)),
		validation.Field(&c.BucketSeconds, validation.NilOrNotEmpty, validation.Min(1), validation.Max(3600)),
	)
}

func validateWindowStart(to *time.Time) validation.RuleFunc {
	return func(value any) error {
		var from time.Time
		if err := validationutil.ExtractValue(&from, value); err != nil {
			return err
		}

		if from.IsZero() {
			return nil
		}
		if to == nil || to.IsZero() {
			return nil
		}

		if from.After(*to) {
			return errors.New("must be before to")
		}
		return nil
	}
}

func validateWindowEnd(from *time.Time) validation.RuleFunc {
	return func(value any) error {
		var to time.Time
		if err := validationutil.ExtractValue(&to, value); err != nil {
			return err
		}

		if to.IsZero() {
			return nil
		}
		if from == nil || from.IsZero() {
			return nil
		}

		if !to.After(*from) {
			return errors.New("must be greater than from")
		}
		return nil
	}
}
