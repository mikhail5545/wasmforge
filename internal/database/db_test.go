package database

import (
	"testing"

	deploymentmodel "github.com/mikhail5545/wasmforge/internal/models/deployment"
	revisionmodel "github.com/mikhail5545/wasmforge/internal/models/deployment/revision"
	routemodel "github.com/mikhail5545/wasmforge/internal/models/route"
)

func TestNewMigratesFreshDatabase(t *testing.T) {
	t.Chdir(t.TempDir())

	db, err := New()
	if err != nil {
		t.Fatalf("migrate fresh database: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get database connection: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	for _, model := range []any{
		&routemodel.AuthValidation{},
		&routemodel.AuthIssuance{},
		&deploymentmodel.ExecutionLimits{},
		&deploymentmodel.FailureResponse{},
		&revisionmodel.ExecutionLimits{},
		&revisionmodel.FailureResponse{},
	} {
		if !db.Migrator().HasTable(model) {
			t.Errorf("missing table for %T", model)
		}
	}
}
