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

package deployment

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	versionmodel "github.com/mikhail5545/wasmforge/internal/models/app/version"
	deploymentmodel "github.com/mikhail5545/wasmforge/internal/models/deployment"
	artifactmodel "github.com/mikhail5545/wasmforge/internal/models/storage/artifact"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestListResolvedByRouteSelectsHighestMatchingVersion(t *testing.T) {
	db, err := database.New(t.TempDir() + "/resolved.db")
	require.NoError(t, err)
	app := createApp(t, db)
	createVersion(t, db, app, "1.2.0")
	want := createVersion(t, db, app, "1.9.0")
	createVersion(t, db, app, "2.0.0")
	routeID := uuid.New()
	deployment := deploymentmodel.Deployment{
		AppID: app.ID, RouteID: routeID, AppVersionConstraint: "^1.0", Enabled: true,
		ExecutionPhase: deploymentmodel.ExecutionPhaseBeforeUpstream, Order: 1, FailurePolicy: deploymentmodel.FailurePolicyClosed,
	}
	require.NoError(t, db.Create(&deployment).Error)

	items, err := New(db).ListResolvedByRoute(context.Background(), routeID)
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, want.ID, items[0].Version.ID)
	assert.Equal(t, app.Type, items[0].App.Type)
	assert.NotEmpty(t, items[0].ObjectRef.Key)
}

func TestListResolvedByRouteHonorsExactVersionID(t *testing.T) {
	db, err := database.New(t.TempDir() + "/resolved.db")
	require.NoError(t, err)
	app := createApp(t, db)
	want := createVersion(t, db, app, "1.0.0")
	createVersion(t, db, app, "2.0.0")
	routeID := uuid.New()
	deployment := deploymentmodel.Deployment{
		AppID: app.ID, RouteID: routeID, AppVersionID: &want.ID, AppVersionConstraint: "*", Enabled: true,
		ExecutionPhase: deploymentmodel.ExecutionPhaseBeforeAuth, Order: 1, FailurePolicy: deploymentmodel.FailurePolicyClosed,
	}
	require.NoError(t, db.Create(&deployment).Error)

	items, err := New(db).ListResolvedByRoute(context.Background(), routeID)
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, want.ID, items[0].Version.ID)
}

func TestListResolvedByRouteIgnoresDisabledDeployments(t *testing.T) {
	db, err := database.New(t.TempDir() + "/resolved.db")
	require.NoError(t, err)
	app := createApp(t, db)
	createVersion(t, db, app, "1.0.0")
	deployment := deploymentmodel.Deployment{
		AppID: app.ID, RouteID: uuid.New(), AppVersionConstraint: "*", Enabled: false,
		ExecutionPhase: deploymentmodel.ExecutionPhaseBeforeAuth, Order: 1, FailurePolicy: deploymentmodel.FailurePolicyClosed,
	}
	require.NoError(t, db.Create(&deployment).Error)
	items, err := New(db).ListResolvedByRoute(context.Background(), deployment.RouteID)
	require.NoError(t, err)
	assert.Empty(t, items)
}

func createApp(t *testing.T, db *gorm.DB) appmodel.App {
	t.Helper()
	app := appmodel.App{Name: "module-" + uuid.NewString(), Slug: uuid.NewString(), ProjectID: uuid.New(), Type: appmodel.TypePlugin, Status: appmodel.StatusActive}
	require.NoError(t, db.Create(&app).Error)
	return app
}

func createVersion(t *testing.T, db *gorm.DB, app appmodel.App, number string) versionmodel.AppVersion {
	t.Helper()
	appID := app.ID
	artifact := artifactmodel.Artifact{
		ID: uuid.New(), AppID: &appID, ProjectID: app.ProjectID, Name: app.Name, Version: number,
		Role: artifactmodel.RolePlugin, Status: artifactmodel.StatusActive,
		ObjectRefBucket: "artifacts", ObjectRefKey: app.ID.String() + "/" + number + ".wasm",
		ChecksumSHA256Hex: uuid.NewString(), SizeBytes: 1,
	}
	require.NoError(t, db.Create(&artifact).Error)
	version := versionmodel.AppVersion{AppID: app.ID, Version: number, ArtifactID: artifact.ID}
	require.NoError(t, db.Create(&version).Error)
	return version
}
