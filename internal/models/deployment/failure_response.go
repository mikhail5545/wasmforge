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
	"net/http"
	"time"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/google/uuid"
	"gorm.io/datatypes"
)

type FailureResponse struct {
	DeploymentID uuid.UUID `gorm:"type:uuid;primaryKey" json:"deploymentId"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`

	StatusCode *int           `json:"statusCode,omitempty"`
	Headers    datatypes.JSON `gorm:"type:jsonb" json:"headers,omitempty"`
	Body       *string        `gorm:"type:text" json:"body,omitempty"`
}

func (*FailureResponse) TableName() string {
	return "deployment_failure_responses"
}

type FailureResponseHeaders struct {
	Headers http.Header `json:"headers"`
}

func (r *FailureResponse) Validate() error {
	return validation.ValidateStruct(r,
		validation.Field(&r.StatusCode, validation.Min(100), validation.Max(599)),
		validation.Field(&r.Body, validation.Length(0, 1024*1024)),
	)
}
