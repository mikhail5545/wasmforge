package deployment

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	deploymentrepo "github.com/mikhail5545/wasmforge/internal/database/deployment"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	deploymentmodel "github.com/mikhail5545/wasmforge/internal/models/deployment"
	"github.com/mikhail5545/wasmforge/internal/proxy/pipeline"
	"github.com/mikhail5545/wasmforge/internal/runtime/core"
	storagecore "github.com/mikhail5545/wasmforge/internal/storage/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type repositoryStub struct {
	items []deploymentrepo.ResolvedDeployment
}

func (r repositoryStub) DB() *gorm.DB                              { return nil }
func (r repositoryStub) WithTx(*gorm.DB) deploymentrepo.Repository { return r }
func (r repositoryStub) ListResolvedByRoute(context.Context, uuid.UUID) ([]deploymentrepo.ResolvedDeployment, error) {
	return r.items, nil
}
func (r repositoryStub) Create(context.Context, *deploymentmodel.Deployment) error { return nil }
func (r repositoryStub) Update(context.Context, *deploymentmodel.Deployment) error { return nil }
func (r repositoryStub) ListByRoute(context.Context, uuid.UUID) ([]deploymentmodel.Deployment, error) {
	return nil, nil
}
func (r repositoryStub) GetAppType(context.Context, uuid.UUID) (appmodel.Type, error) {
	return appmodel.TypePlugin, nil
}
func (r repositoryStub) Get(context.Context, uuid.UUID) (*deploymentmodel.Deployment, error) {
	return nil, nil
}
func (r repositoryStub) SetEnabled(context.Context, uuid.UUID, bool) error { return nil }
func (r repositoryStub) Delete(context.Context, uuid.UUID) error           { return nil }
func (r repositoryStub) AppendRevision(context.Context, *deploymentmodel.DeploymentRevision) error {
	return nil
}
func (r repositoryStub) ListRevisions(context.Context, uuid.UUID) ([]deploymentmodel.DeploymentRevision, error) {
	return nil, nil
}
func (r repositoryStub) GetRevision(context.Context, uuid.UUID, uint64) (*deploymentmodel.DeploymentRevision, error) {
	return nil, nil
}

type runtimeStub struct{}

func (runtimeStub) Invoke(context.Context, core.InvocationRequest) (core.InvocationResult, error) {
	return core.InvocationResult{Outcome: core.OutcomeContinue}, nil
}
func (runtimeStub) Preload(context.Context, core.ModuleRef) error { return nil }
func (runtimeStub) Evict(context.Context, core.ModuleRef) error   { return nil }
func (runtimeStub) Close(context.Context) error                   { return nil }

func TestBuildPlanBridgesResolvedDeploymentsToCompiler(t *testing.T) {
	deployment := deploymentmodel.Deployment{
		ID: uuid.New(), AppID: uuid.New(), RouteID: uuid.New(), AppVersionConstraint: "*",
		ExecutionPhase: deploymentmodel.ExecutionPhaseBeforeUpstream, Order: 1,
		FailurePolicy: deploymentmodel.FailurePolicyClosed, Enabled: true,
	}
	repository := repositoryStub{items: []deploymentrepo.ResolvedDeployment{{
		Deployment: deployment, App: appmodel.App{Type: appmodel.TypePlugin},
		ObjectRef: storagecore.ObjectRef{Bucket: storagecore.BucketTypeArtifacts, Key: "module.wasm"},
	}}}
	service := New(repository, runtimeStub{})
	plan, err := service.BuildPlan(context.Background(), BuildParams{
		RouteID:  deployment.RouteID,
		Upstream: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }),
	})
	require.NoError(t, err)
	require.Len(t, plan.Plugins[core.ExecutionPhaseBeforeUpstream], 1)
	assert.Equal(t, "module.wasm", plan.Plugins[core.ExecutionPhaseBeforeUpstream][0].Ref.Ref.Key)

	handler := pipeline.NewHTTPHandler(plan, 1024)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
	assert.Equal(t, http.StatusNoContent, recorder.Code)
}
