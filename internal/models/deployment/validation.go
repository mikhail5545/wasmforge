package deployment

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Masterminds/semver/v3"
	"github.com/google/uuid"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
)

var pluginPhases = map[ExecutionPhase]struct{}{
	ExecutionPhaseBeforeAuth: {}, ExecutionPhaseAfterAuth: {},
	ExecutionPhaseBeforeUpstream: {}, ExecutionPhaseAfterUpstream: {},
	ExecutionPhaseOnError: {},
}

func (d Deployment) Validate() error {
	if d.AppID == uuid.Nil {
		return errors.New("app_id is required")
	}
	if d.RouteID == uuid.Nil {
		return errors.New("route_id is required")
	}
	if d.AppVersionID == nil && d.AppVersionConstraint == "" {
		return errors.New("app_version_id or app_version_constraint is required")
	}
	if d.AppVersionConstraint != "" {
		if _, err := semver.NewConstraint(d.AppVersionConstraint); err != nil {
			return fmt.Errorf("invalid app_version_constraint: %w", err)
		}
	}
	if d.FailurePolicy != "" && d.FailurePolicy != FailurePolicyClosed && d.FailurePolicy != FailurePolicyOpen {
		return fmt.Errorf("invalid failure_policy %q", d.FailurePolicy)
	}
	if len(d.Config) > 0 && !json.Valid(d.Config) {
		return errors.New("config must contain valid JSON")
	}
	return nil
}

func (d Deployment) ValidateFor(appType appmodel.Type) error {
	if err := d.Validate(); err != nil {
		return err
	}
	switch appType {
	case appmodel.TypeApp:
		if d.ExecutionPhase != ExecutionPhaseTerminal {
			return fmt.Errorf("app deployments require phase %q", ExecutionPhaseTerminal)
		}
		if d.Order != 0 {
			return errors.New("terminal app deployment order must be zero")
		}
	case appmodel.TypePlugin:
		if _, ok := pluginPhases[d.ExecutionPhase]; !ok {
			return fmt.Errorf("plugin deployment has invalid phase %q", d.ExecutionPhase)
		}
		if d.Order < 1 {
			return errors.New("plugin deployment order must be at least one")
		}
	default:
		return fmt.Errorf("unsupported app type %q", appType)
	}
	return nil
}
