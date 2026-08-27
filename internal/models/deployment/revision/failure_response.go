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
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/models/deployment"
	"gorm.io/datatypes"
)

type FailureResponse struct {
	DeploymentRevisionID uuid.UUID `gorm:"type:uuid;primaryKey" json:"deploymentRevisionId"`
	CreatedAt            time.Time `json:"createdAt"`

	StatusCode *int           `json:"statusCode,omitempty"`
	Headers    datatypes.JSON `gorm:"type:jsonb" json:"headers,omitempty"`
	Body       *string        `gorm:"type:text" json:"body,omitempty"`
}

func (*FailureResponse) TableName() string {
	return "deployment_revisions_failure_responses"
}

type FailureResponseHeaders struct {
	Headers http.Header `json:"headers"`
}

func FailureResponseFromDeploymentFailureResponse(fr *deployment.FailureResponse, revisionID uuid.UUID) *FailureResponse {
	if fr == nil {
		return nil
	}
	return &FailureResponse{
		DeploymentRevisionID: revisionID,
		StatusCode:           fr.StatusCode,
		Headers:              fr.Headers,
		Body:                 fr.Body,
	}
}

func (r *FailureResponse) Apply() *deployment.FailureResponse {
	if r == nil {
		return nil
	}
	return &deployment.FailureResponse{
		StatusCode: r.StatusCode,
		Headers:    r.Headers,
		Body:       r.Body,
	}
}
