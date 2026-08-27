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
