package app

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	routemodel "github.com/mikhail5545/wasmforge/internal/models/route"
	"github.com/mikhail5545/wasmforge/internal/proxy"
	"github.com/mikhail5545/wasmforge/internal/proxy/pipeline"
	"gorm.io/gorm"
)

type deploymentRebuilder struct {
	db      *gorm.DB
	factory *proxy.PipelineFactory
	auth    pipeline.Authenticator
}

func (r deploymentRebuilder) RebuildRoute(ctx context.Context, routeID uuid.UUID) error {
	if r.factory == nil {
		return fmt.Errorf("pipeline factory is not configured")
	}
	var route routemodel.Route
	if err := r.db.WithContext(ctx).Preload("Methods").First(&route, "id = ?", routeID).Error; err != nil {
		return err
	}
	if !route.Enabled {
		return nil
	}
	return r.factory.Assemble(ctx, &route, r.auth)
}
