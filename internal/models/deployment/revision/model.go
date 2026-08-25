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
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/models/deployment"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type Action string

const (
	ActionCreated            Action = "created"
	ActionUpdated            Action = "updated"
	ActionEnabled            Action = "enabled"
	ActionDisabled           Action = "disabled"
	ActionRolledBack         Action = "rolled_back"
	ActionDeleted            Action = "deleted"
	ActionRebuildCompensated Action = "rebuild_compensated"
)

type DeploymentRevision struct {
	ID           uuid.UUID      `gorm:"type:uuid;primaryKey" json:"id"`
	CreatedAt    time.Time      `json:"created_at"`
	DeploymentID uuid.UUID      `gorm:"type:uuid;not null;index;uniqueIndex:idx_deployment_revision_number,priority:1" json:"deployment_id"`
	Number       uint64         `gorm:"not null;uniqueIndex:idx_deployment_revision_number,priority:2" json:"number"`
	Action       Action         `gorm:"type:varchar(32);not null;index" json:"action"`
	Snapshot     datatypes.JSON `gorm:"type:jsonb;not null" json:"snapshot"`
	SourceNumber *uint64        `json:"source_number,omitempty"`
}

func (*DeploymentRevision) TableName() string { return "deployment_revisions" }

func (r *DeploymentRevision) BeforeCreate(_ *gorm.DB) (err error) {
	if r.ID == uuid.Nil {
		r.ID, err = uuid.NewV7()
	}
	return err
}

func (r *DeploymentRevision) DecodeSnapshot() (*deployment.Snapshot, error) {
	var snapshot *deployment.Snapshot
	if err := json.Unmarshal(r.Snapshot, &snapshot); err != nil {
		return nil, fmt.Errorf("decode deployment revision %d: %w", r.Number, err)
	}
	return snapshot, nil
}
