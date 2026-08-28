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

package version

import (
	"github.com/google/uuid"
	"gorm.io/datatypes"
)

type Kind string
type Entrypoint string

const (
	KindApp    Kind = "app"
	KindPlugin Kind = "plugin"

	EntrypointOnRequest      Entrypoint = "on_request"
	EntrypointOnResponse     Entrypoint = "on_response"
	EntrypointBeforeAuth     Entrypoint = "before_auth"
	EntrypointAfterAuth      Entrypoint = "after_auth"
	EntrypointBeforeUpstream Entrypoint = "before_upstream"
	EntrypointAfterUpstream  Entrypoint = "after_upstream"
	EntrypointOnError        Entrypoint = "on_error"
	EntrypointTerminal       Entrypoint = "terminal"
)

func (k Kind) String() string {
	return string(k)
}

func (e Entrypoint) String() string {
	return string(e)
}

type AppVersionArtifact struct {
	AppVersionID     uuid.UUID      `gorm:"type:uuid;primaryKey" json:"appVersionId"`
	ArtifactObjectID uuid.UUID      `gorm:"type:uuid;not null;index" json:"artifactObjectId"`
	Kind             Kind           `gorm:"type:varchar(32);not null;index" json:"kind"`
	Entrypoint       Entrypoint     `gorm:"type:varchar(32);not null;index" json:"entrypoint"`
	Metadata         datatypes.JSON `gorm:"type:jsonb;default:'{}'" json:"metadata"`
}

func (*AppVersionArtifact) TableName() string {
	return "app_version_artifacts"
}
