package database

import (
	"testing"

	"github.com/google/uuid"
	deploymentmodel "github.com/mikhail5545/wasmforge/internal/models/deployment"
	"github.com/stretchr/testify/require"
)

func TestDeploymentSchemaRejectsDuplicatePhaseOrder(t *testing.T) {
	db, err := New(t.TempDir() + "/schema.db")
	require.NoError(t, err)

	routeID := uuid.New()
	first := deploymentmodel.Deployment{
		AppID: uuid.New(), RouteID: routeID, AppVersionConstraint: "*",
		ExecutionPhase: deploymentmodel.ExecutionPhaseBeforeAuth, Order: 1,
		FailurePolicy: deploymentmodel.FailurePolicyClosed,
	}
	require.NoError(t, db.Create(&first).Error)

	duplicate := deploymentmodel.Deployment{
		AppID: uuid.New(), RouteID: routeID, AppVersionConstraint: "*",
		ExecutionPhase: deploymentmodel.ExecutionPhaseBeforeAuth, Order: 1,
		FailurePolicy: deploymentmodel.FailurePolicyClosed,
	}
	require.Error(t, db.Create(&duplicate).Error)
}

func TestDeploymentSchemaAllowsSameOrderInDifferentPhases(t *testing.T) {
	db, err := New(t.TempDir() + "/schema.db")
	require.NoError(t, err)

	routeID := uuid.New()
	beforeAuth := deploymentmodel.Deployment{
		AppID: uuid.New(), RouteID: routeID, AppVersionConstraint: "*",
		ExecutionPhase: deploymentmodel.ExecutionPhaseBeforeAuth, Order: 1,
		FailurePolicy: deploymentmodel.FailurePolicyClosed,
	}
	beforeUpstream := deploymentmodel.Deployment{
		AppID: uuid.New(), RouteID: routeID, AppVersionConstraint: "*",
		ExecutionPhase: deploymentmodel.ExecutionPhaseBeforeUpstream, Order: 1,
		FailurePolicy: deploymentmodel.FailurePolicyClosed,
	}
	require.NoError(t, db.Create(&beforeAuth).Error)
	require.NoError(t, db.Create(&beforeUpstream).Error)
}
