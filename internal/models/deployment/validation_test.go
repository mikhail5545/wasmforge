package deployment

import (
	"testing"

	"github.com/google/uuid"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	"github.com/stretchr/testify/require"
)

func validDeployment() Deployment {
	return Deployment{AppID: uuid.New(), RouteID: uuid.New(), AppVersionConstraint: "^1.2", ExecutionPhase: ExecutionPhaseBeforeUpstream, Order: 1, FailurePolicy: FailurePolicyClosed}
}

func TestDeploymentValidateForPlugin(t *testing.T) {
	d := validDeployment()
	require.NoError(t, d.ValidateFor(appmodel.TypePlugin))

	d.ExecutionPhase = ExecutionPhaseTerminal
	require.ErrorContains(t, d.ValidateFor(appmodel.TypePlugin), "invalid phase")

	d = validDeployment()
	d.Order = 0
	require.ErrorContains(t, d.ValidateFor(appmodel.TypePlugin), "at least one")
}

func TestDeploymentValidateForApp(t *testing.T) {
	d := validDeployment()
	d.ExecutionPhase = ExecutionPhaseTerminal
	d.Order = 0
	require.NoError(t, d.ValidateFor(appmodel.TypeApp))

	d.ExecutionPhase = ExecutionPhaseAfterUpstream
	require.ErrorContains(t, d.ValidateFor(appmodel.TypeApp), "require phase")
}

func TestDeploymentValidateVersionAndConfig(t *testing.T) {
	d := validDeployment()
	d.AppVersionConstraint = "not a constraint"
	require.ErrorContains(t, d.Validate(), "invalid app_version_constraint")

	d = validDeployment()
	d.Config = []byte("{")
	require.ErrorContains(t, d.Validate(), "valid JSON")
}

func TestDeploymentAllowsResolvedVersionWithoutConstraint(t *testing.T) {
	d := validDeployment()
	versionID := uuid.New()
	d.AppVersionID = &versionID
	d.AppVersionConstraint = ""
	require.NoError(t, d.Validate())
}
