package legacy

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	versionmodel "github.com/mikhail5545/wasmforge/internal/models/app/version"
	deploymentmodel "github.com/mikhail5545/wasmforge/internal/models/deployment"
	pluginmodel "github.com/mikhail5545/wasmforge/internal/models/plugin"
	routemodel "github.com/mikhail5545/wasmforge/internal/models/route"
	routepluginmodel "github.com/mikhail5545/wasmforge/internal/models/route/plugins"
	artifactmodel "github.com/mikhail5545/wasmforge/internal/models/storage/artifact"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBackfillIsIdempotent(t *testing.T) {
	db, err := database.New(t.TempDir() + "/migration.db")
	require.NoError(t, err)
	plugin := pluginmodel.Plugin{Name: "Header Auth", Version: "1.2.3", Filename: "header-auth.wasm", Checksum: "abc"}
	require.NoError(t, db.Create(&plugin).Error)
	route := routemodel.Route{ID: uuid.New(), Path: "/legacy", TargetURL: "http://example.test"}
	require.NoError(t, db.Create(&route).Error)
	config := `{"audience":"api"}`
	binding := routepluginmodel.RoutePlugin{RouteID: route.ID, PluginID: plugin.ID, VersionConstraint: "^1", ExecutionOrder: 1, Config: &config}
	require.NoError(t, db.Create(&binding).Error)

	require.NoError(t, Backfill(context.Background(), db, "/var/lib/wasmforge/uploads"))
	require.NoError(t, Backfill(context.Background(), db, "/var/lib/wasmforge/uploads"))

	var apps []appmodel.App
	var versions []versionmodel.AppVersion
	var artifacts []artifactmodel.Artifact
	var deployments []deploymentmodel.Deployment
	var revisions []deploymentmodel.DeploymentRevision
	require.NoError(t, db.Find(&apps).Error)
	require.NoError(t, db.Find(&versions).Error)
	require.NoError(t, db.Find(&artifacts).Error)
	require.NoError(t, db.Find(&deployments).Error)
	require.NoError(t, db.Find(&revisions).Error)
	require.Len(t, apps, 1)
	require.Len(t, versions, 1)
	require.Len(t, artifacts, 1)
	require.Len(t, deployments, 1)
	require.Len(t, revisions, 1)
	assert.Equal(t, plugin.Version, versions[0].Version)
	assert.Equal(t, "^1", deployments[0].AppVersionConstraint)
	assert.Equal(t, uint64(1), deployments[0].Revision)
	assert.Equal(t, deploymentmodel.RevisionActionCreated, revisions[0].Action)
	assert.JSONEq(t, config, string(deployments[0].Config))
	assert.Equal(t, "/var/lib/wasmforge/uploads/header-auth.wasm", artifacts[0].ObjectRefKey)
}
