package deployment

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/mikhail5545/wasmforge/internal/database"
	deploymentrepo "github.com/mikhail5545/wasmforge/internal/database/deployment"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	deploymentmodel "github.com/mikhail5545/wasmforge/internal/models/deployment"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type rebuilderFunc func(context.Context, uuid.UUID) error

func (f rebuilderFunc) RebuildRoute(ctx context.Context, id uuid.UUID) error { return f(ctx, id) }

func TestSetEnabledRollsBackWhenRouteRebuildFails(t *testing.T) {
	db, err := database.New(t.TempDir() + "/deployment.db")
	require.NoError(t, err)
	app := appmodel.App{Name: "plugin", Slug: "plugin", ProjectID: uuid.New(), Type: appmodel.TypePlugin, Status: appmodel.StatusActive}
	require.NoError(t, db.Create(&app).Error)
	model := deploymentmodel.Deployment{
		AppID: app.ID, RouteID: uuid.New(), AppVersionConstraint: "*",
		ExecutionPhase: deploymentmodel.ExecutionPhaseBeforeUpstream, Order: 1,
		FailurePolicy: deploymentmodel.FailurePolicyClosed, Enabled: false,
	}
	require.NoError(t, db.Create(&model).Error)
	service := New(deploymentrepo.New(db), nil)
	service.ConfigureRebuilder(rebuilderFunc(func(context.Context, uuid.UUID) error { return errors.New("plan failed") }))

	err = service.SetEnabled(context.Background(), model.ID, true)
	require.ErrorContains(t, err, "rebuild route")
	loaded, err := deploymentrepo.New(db).Get(context.Background(), model.ID)
	require.NoError(t, err)
	assert.False(t, loaded.Enabled)
	revisions, err := deploymentrepo.New(db).ListRevisions(context.Background(), model.ID)
	require.NoError(t, err)
	require.Len(t, revisions, 2)
	assert.Equal(t, deploymentmodel.RevisionActionRebuildCompensated, revisions[0].Action)
	assert.Equal(t, deploymentmodel.RevisionActionEnabled, revisions[1].Action)
}

func TestCreateRequiresDisabledDraft(t *testing.T) {
	service := &Service{}
	err := service.Create(context.Background(), &deploymentmodel.Deployment{Enabled: true})
	require.ErrorContains(t, err, "created disabled")
}

func TestRollbackRestoresSnapshotAndAppendsAuditRevision(t *testing.T) {
	db, err := database.New(t.TempDir() + "/rollback.db")
	require.NoError(t, err)
	app := appmodel.App{Name: "plugin", Slug: "rollback-plugin", ProjectID: uuid.New(), Type: appmodel.TypePlugin, Status: appmodel.StatusActive}
	require.NoError(t, db.Create(&app).Error)
	repository := deploymentrepo.New(db)
	service := New(repository, nil)
	model := deploymentmodel.Deployment{
		AppID: app.ID, RouteID: uuid.New(), AppVersionConstraint: "*",
		ExecutionPhase: deploymentmodel.ExecutionPhaseBeforeUpstream, Order: 1,
		FailurePolicy: deploymentmodel.FailurePolicyClosed,
	}

	require.NoError(t, service.Create(context.Background(), &model))
	updated := model
	updated.Order = 2
	updateRevision, err := service.Update(context.Background(), model.ID, &updated)
	require.NoError(t, err)
	assert.Equal(t, deploymentmodel.RevisionActionUpdated, updateRevision.Action)
	revision, err := service.Rollback(context.Background(), model.ID, 1)
	require.NoError(t, err)
	assert.Equal(t, uint64(3), revision.Number)
	assert.Equal(t, deploymentmodel.RevisionActionRolledBack, revision.Action)
	assert.Equal(t, uint64(1), *revision.SourceNumber)

	loaded, err := repository.Get(context.Background(), model.ID)
	require.NoError(t, err)
	assert.False(t, loaded.Enabled)
	assert.Equal(t, 1, loaded.Order)

	revisions, err := repository.ListRevisions(context.Background(), model.ID)
	require.NoError(t, err)
	require.Len(t, revisions, 3)
	assert.Equal(t, deploymentmodel.RevisionActionRolledBack, revisions[0].Action)
	assert.Equal(t, deploymentmodel.RevisionActionUpdated, revisions[1].Action)
	assert.Equal(t, deploymentmodel.RevisionActionCreated, revisions[2].Action)
}

func TestDeletePreservesRevisionHistory(t *testing.T) {
	db, err := database.New(t.TempDir() + "/delete.db")
	require.NoError(t, err)
	app := appmodel.App{Name: "plugin", Slug: "delete-plugin", ProjectID: uuid.New(), Type: appmodel.TypePlugin, Status: appmodel.StatusActive}
	require.NoError(t, db.Create(&app).Error)
	repository := deploymentrepo.New(db)
	service := New(repository, nil)
	model := deploymentmodel.Deployment{
		AppID: app.ID, RouteID: uuid.New(), AppVersionConstraint: "*",
		ExecutionPhase: deploymentmodel.ExecutionPhaseBeforeUpstream, Order: 1,
		FailurePolicy: deploymentmodel.FailurePolicyClosed,
	}

	require.NoError(t, service.Create(context.Background(), &model))
	require.NoError(t, service.Delete(context.Background(), model.ID))

	_, err = repository.Get(context.Background(), model.ID)
	require.Error(t, err)
	revisions, err := service.ListRevisions(context.Background(), model.ID)
	require.NoError(t, err)
	require.Len(t, revisions, 2)
	assert.Equal(t, deploymentmodel.RevisionActionDeleted, revisions[0].Action)
	assert.Equal(t, deploymentmodel.RevisionActionCreated, revisions[1].Action)
}
