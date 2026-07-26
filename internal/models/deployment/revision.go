package deployment

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type RevisionAction string

const (
	RevisionActionCreated            RevisionAction = "created"
	RevisionActionUpdated            RevisionAction = "updated"
	RevisionActionEnabled            RevisionAction = "enabled"
	RevisionActionDisabled           RevisionAction = "disabled"
	RevisionActionRolledBack         RevisionAction = "rolled_back"
	RevisionActionDeleted            RevisionAction = "deleted"
	RevisionActionRebuildCompensated RevisionAction = "rebuild_compensated"
)

type DeploymentSnapshot struct {
	AppID                uuid.UUID      `json:"app_id"`
	RouteID              uuid.UUID      `json:"route_id"`
	AppVersionID         *uuid.UUID     `json:"app_version_id,omitempty"`
	AppVersionConstraint string         `json:"app_version_constraint"`
	ExecutionPhase       ExecutionPhase `json:"execution_phase"`
	Order                int            `json:"order"`
	FailurePolicy        FailurePolicy  `json:"failure_policy"`
	Config               datatypes.JSON `json:"config,omitempty"`
	Enabled              bool           `json:"enabled"`
}

type DeploymentRevision struct {
	ID           uuid.UUID      `gorm:"type:uuid;primaryKey" json:"id"`
	CreatedAt    time.Time      `json:"created_at"`
	DeploymentID uuid.UUID      `gorm:"type:uuid;not null;index;uniqueIndex:idx_deployment_revision_number,priority:1" json:"deployment_id"`
	Number       uint64         `gorm:"not null;uniqueIndex:idx_deployment_revision_number,priority:2" json:"number"`
	Action       RevisionAction `gorm:"type:varchar(32);not null;index" json:"action"`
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

func SnapshotOf(model *Deployment) DeploymentSnapshot {
	return DeploymentSnapshot{
		AppID: model.AppID, RouteID: model.RouteID,
		AppVersionID: model.AppVersionID, AppVersionConstraint: model.AppVersionConstraint,
		ExecutionPhase: model.ExecutionPhase, Order: model.Order,
		FailurePolicy: model.FailurePolicy, Config: append(datatypes.JSON(nil), model.Config...),
		Enabled: model.Enabled,
	}
}

func (s DeploymentSnapshot) Apply(model *Deployment) {
	model.AppID, model.RouteID = s.AppID, s.RouteID
	model.AppVersionID, model.AppVersionConstraint = s.AppVersionID, s.AppVersionConstraint
	model.ExecutionPhase, model.Order = s.ExecutionPhase, s.Order
	model.FailurePolicy = s.FailurePolicy
	model.Config = append(datatypes.JSON(nil), s.Config...)
	model.Enabled = s.Enabled
}

func EncodeSnapshot(model *Deployment) (datatypes.JSON, error) {
	value, err := json.Marshal(SnapshotOf(model))
	if err != nil {
		return nil, fmt.Errorf("encode deployment snapshot: %w", err)
	}
	return value, nil
}

func (r DeploymentRevision) DecodeSnapshot() (DeploymentSnapshot, error) {
	var snapshot DeploymentSnapshot
	if err := json.Unmarshal(r.Snapshot, &snapshot); err != nil {
		return snapshot, fmt.Errorf("decode deployment revision %d: %w", r.Number, err)
	}
	return snapshot, nil
}
