package deployment

import (
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

type Snapshot struct {
	AppID                uuid.UUID       `json:"app_id"`
	RouteID              uuid.UUID       `json:"route_id"`
	AppVersionID         *uuid.UUID      `json:"app_version_id,omitempty"`
	AppVersionConstraint string          `json:"app_version_constraint"`
	ExecutionPhase       ExecutionPhase  `json:"execution_phase"`
	Order                int             `json:"order"`
	FailurePolicy        FailurePolicy   `json:"failure_policy"`
	Limits               ExecutionLimits `json:"limits,omitempty"`
	FailureResponse      FailureResponse `json:"failure_response,omitempty"`
	Config               datatypes.JSON  `json:"config,omitempty"`
	Enabled              bool            `json:"enabled"`
}

func (d *Deployment) Snapshot() Snapshot {
	return Snapshot{
		AppID: d.AppID, RouteID: d.RouteID,
		AppVersionID: d.AppVersionID, AppVersionConstraint: d.AppVersionConstraint,
		ExecutionPhase: d.ExecutionPhase, Order: d.Order,
		FailurePolicy: d.FailurePolicy, Limits: d.Limits, FailureResponse: d.FailureResponse,
		Config:  append(datatypes.JSON(nil), d.Config...),
		Enabled: d.Enabled,
	}
}

func (s Snapshot) Apply(model *Deployment) {
	model.AppID, model.RouteID = s.AppID, s.RouteID
	model.AppVersionID, model.AppVersionConstraint = s.AppVersionID, s.AppVersionConstraint
	model.ExecutionPhase, model.Order = s.ExecutionPhase, s.Order
	model.FailurePolicy = s.FailurePolicy
	model.Limits, model.FailureResponse = s.Limits, s.FailureResponse
	model.Config = append(datatypes.JSON(nil), s.Config...)
	model.Enabled = s.Enabled
}

func (d *Deployment) EncodeSnapshot() (datatypes.JSON, error) {
	value, err := json.Marshal(d.Snapshot())
	if err != nil {
		return nil, fmt.Errorf("encode deployment snapshot: %w", err)
	}
	return value, nil
}
