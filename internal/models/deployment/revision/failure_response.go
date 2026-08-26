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
