package database

import (
	"fmt"

	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	appversionmodel "github.com/mikhail5545/wasmforge/internal/models/app/version"
	authaudit "github.com/mikhail5545/wasmforge/internal/models/auth/audit"
	deploymentmodel "github.com/mikhail5545/wasmforge/internal/models/deployment"
	revisionmodel "github.com/mikhail5545/wasmforge/internal/models/deployment/revision"
	projectmodel "github.com/mikhail5545/wasmforge/internal/models/project"
	"github.com/mikhail5545/wasmforge/internal/models/proxy/config"
	proxystatsmodel "github.com/mikhail5545/wasmforge/internal/models/proxy/stats"
	"github.com/mikhail5545/wasmforge/internal/models/route"
	"github.com/mikhail5545/wasmforge/internal/models/route/method"
	cryptoentry "github.com/mikhail5545/wasmforge/internal/models/storage/crypto/entry"
	cryptomaterial "github.com/mikhail5545/wasmforge/internal/models/storage/crypto/material"
	objectmodel "github.com/mikhail5545/wasmforge/internal/models/storage/object"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type Databased interface {
	DB() *gorm.DB
}

func New() (*gorm.DB, error) {
	db, err := gorm.Open(sqlite.Open("wasmforge.db?_journal_mode=WAL&_busy_timeout=5000&_sync=NORMAL"), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %v", err)
	}

	err = db.AutoMigrate(
		&projectmodel.Project{},
		&appmodel.App{},
		&objectmodel.ArtifactObject{},
		&appversionmodel.AppVersion{},
		&route.Route{},
		&deploymentmodel.FailureResponse{},
		&deploymentmodel.ExecutionLimits{},
		&deploymentmodel.Deployment{},
		&revisionmodel.FailureResponse{},
		&revisionmodel.ExecutionLimits{},
		&revisionmodel.DeploymentRevision{},
		&route.AuthConfig{},
		&route.AuthValidation{},
		&route.AuthIssuance{},
		&cryptomaterial.CryptoMaterial{},
		&cryptoentry.CryptoMaterialEntry{},
		&authaudit.AuthAudit{},
		&config.Config{},
		&proxystatsmodel.RequestStat{},
		&method.RouteMethod{},
	)
	if err != nil {
		sqlDB, _ := db.DB()
		_ = sqlDB.Close()
		return nil, fmt.Errorf("failed to migrate database: %v", err)
	}
	return db, nil
}
