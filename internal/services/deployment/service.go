package deployment

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	apprepo "github.com/mikhail5545/wasmforge/internal/database/app"
	versionrepo "github.com/mikhail5545/wasmforge/internal/database/app/version"
	deploymentrepo "github.com/mikhail5545/wasmforge/internal/database/deployment"
	revisionrepo "github.com/mikhail5545/wasmforge/internal/database/deployment/revision"
	artifactrepo "github.com/mikhail5545/wasmforge/internal/database/storage/artifact"
	"github.com/mikhail5545/wasmforge/internal/proxy/pipeline"
	"github.com/mikhail5545/wasmforge/internal/runtime/core"
	"go.uber.org/zap"
)

type Service struct {
	deploymentRepo deploymentrepo.Repository
	appRepo        apprepo.Repository
	revisionRepo   revisionrepo.Repository
	artifactRepo   artifactrepo.Repository
	appVersionRepo versionrepo.Repository
	compiler       pipeline.Compiler
	rebuilder      Rebuilder
	logger         *zap.Logger
}

type Rebuilder interface {
	RebuildRoute(context.Context, uuid.UUID) error
}

func (s *Service) ConfigureRebuilder(rebuilder Rebuilder) { s.rebuilder = rebuilder }

func New(repository deploymentrepo.Repository, runtime core.Runtime) *Service {
	return &Service{deploymentRepo: repository, compiler: pipeline.Compiler{Runtime: runtime}}
}

type BuildParams struct {
	RouteID       uuid.UUID
	Upstream      http.Handler
	Authenticator pipeline.Authenticator
	BodyLimit     int64
}

func (s *Service) BuildPlan(ctx context.Context, params BuildParams) (*pipeline.Pipeline, error) {
	items, err := s.listResolvedByRoute(ctx, params.RouteID)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("no deployments found for route %s", params.RouteID)
	}
	resolved := make([]pipeline.ResolvedDeployment, 0, len(items))
	for _, item := range items {
		ref := item.ObjectRef
		resolved = append(resolved, pipeline.ResolvedDeployment{
			Deployment: *item.Deployment,
			AppType:    item.App.Type,
			Module:     core.ModuleRef{Ref: &ref},
		})
	}
	return s.compiler.Build(ctx, pipeline.CompileSpec{
		Deployments: resolved, Upstream: params.Upstream,
		Authenticator: params.Authenticator, BodyLimit: params.BodyLimit,
	})
}

func (s *Service) CompileRoutePlan(
	ctx context.Context,
	routeID uuid.UUID,
	upstream http.Handler,
	authenticator pipeline.Authenticator,
	bodyLimit int64,
) (*pipeline.Pipeline, error) {
	return s.BuildPlan(ctx, BuildParams{
		RouteID:       routeID,
		Upstream:      upstream,
		Authenticator: authenticator,
		BodyLimit:     bodyLimit,
	})
}
