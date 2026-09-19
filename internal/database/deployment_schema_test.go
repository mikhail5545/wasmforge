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
