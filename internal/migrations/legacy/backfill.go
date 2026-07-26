package legacy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	versionmodel "github.com/mikhail5545/wasmforge/internal/models/app/version"
	deploymentmodel "github.com/mikhail5545/wasmforge/internal/models/deployment"
	pluginmodel "github.com/mikhail5545/wasmforge/internal/models/plugin"
	projectmodel "github.com/mikhail5545/wasmforge/internal/models/project"
	routepluginmodel "github.com/mikhail5545/wasmforge/internal/models/route/plugins"
	artifactmodel "github.com/mikhail5545/wasmforge/internal/models/storage/artifact"
	"github.com/mikhail5545/wasmforge/internal/runtime/abi"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

const ProjectSlug = "legacy-import"

func Backfill(ctx context.Context, db *gorm.DB, uploadDir string) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		project := projectmodel.Project{Name: "Legacy imports", Slug: ProjectSlug, Status: projectmodel.StatusActive}
		if err := tx.Where("slug = ?", ProjectSlug).FirstOrCreate(&project).Error; err != nil {
			return err
		}

		var plugins []pluginmodel.Plugin
		if err := tx.Order("created_at ASC").Find(&plugins).Error; err != nil {
			return err
		}
		apps := make(map[string]appmodel.App)
		for _, plugin := range plugins {
			app, ok := apps[plugin.Name]
			if !ok {
				app = appmodel.App{Name: plugin.Name, Slug: legacySlug(plugin.Name), ProjectID: project.ID, Status: appmodel.StatusActive, Type: appmodel.TypePlugin}
				if err := tx.Where("project_id = ? AND slug = ?", project.ID, app.Slug).FirstOrCreate(&app).Error; err != nil {
					return err
				}
				apps[plugin.Name] = app
			}
			metadata, _ := json.Marshal(map[string]any{"abi": string(abi.VersionV1), "legacy": true})
			artifact := artifactmodel.Artifact{
				AppID: &app.ID, ProjectID: project.ID, Name: plugin.Name, Version: plugin.Version,
				Role: artifactmodel.RolePlugin, Status: artifactmodel.StatusActive, ContentType: "application/wasm",
				ObjectRefBucket: "artifacts", ObjectRefKey: filepath.Join(uploadDir, plugin.Filename),
				ChecksumSHA256Hex: plugin.Checksum, Metadata: string(metadata),
			}
			lookup := tx.Where("project_id = ? AND name = ? AND version = ? AND role = ?", project.ID, plugin.Name, plugin.Version, artifactmodel.RolePlugin).First(&artifact)
			if lookup.Error != nil {
				if !errors.Is(lookup.Error, gorm.ErrRecordNotFound) {
					return lookup.Error
				}
				artifact.ID = uuid.New()
				if err := tx.Create(&artifact).Error; err != nil {
					return err
				}
			}
			version := versionmodel.AppVersion{AppID: app.ID, Version: plugin.Version, ArtifactID: artifact.ID}
			if err := tx.Where("app_id = ? AND version = ?", app.ID, plugin.Version).FirstOrCreate(&version).Error; err != nil {
				return err
			}
		}

		var bindings []routepluginmodel.RoutePlugin
		if err := tx.Preload("Plugin").Find(&bindings).Error; err != nil {
			return err
		}
		for _, binding := range bindings {
			app, ok := apps[binding.Plugin.Name]
			if !ok {
				continue
			}
			config := datatypes.JSON([]byte("{}"))
			if binding.Config != nil && json.Valid([]byte(*binding.Config)) {
				config = datatypes.JSON([]byte(*binding.Config))
			}
			deployment := deploymentmodel.Deployment{
				AppID: app.ID, RouteID: binding.RouteID, AppVersionConstraint: binding.VersionConstraint,
				ExecutionPhase: deploymentmodel.ExecutionPhaseBeforeUpstream, Order: binding.ExecutionOrder,
				FailurePolicy: deploymentmodel.FailurePolicyClosed, Config: config, Enabled: true, Revision: 1,
			}
			result := tx.Where("route_id = ? AND execution_phase = ? AND `order` = ?", binding.RouteID, deployment.ExecutionPhase, deployment.Order).FirstOrCreate(&deployment)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 1 {
				snapshot, err := deploymentmodel.EncodeSnapshot(&deployment)
				if err != nil {
					return err
				}
				revision := deploymentmodel.DeploymentRevision{
					DeploymentID: deployment.ID, Number: 1,
					Action: deploymentmodel.RevisionActionCreated, Snapshot: snapshot,
				}
				if err := tx.Create(&revision).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func legacySlug(name string) string {
	normalized := strings.ToLower(strings.TrimSpace(name))
	normalized = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, normalized)
	normalized = strings.Trim(normalized, "-")
	sum := sha256.Sum256([]byte(name))
	if normalized == "" {
		normalized = "module"
	}
	return fmt.Sprintf("legacy-%s-%s", normalized, hex.EncodeToString(sum[:4]))
}
