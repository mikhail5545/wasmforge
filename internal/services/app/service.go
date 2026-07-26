package app

import (
	"context"
	"errors"
	"fmt"
	"mime/multipart"

	"github.com/Masterminds/semver/v3"
	"github.com/google/uuid"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	versionmodel "github.com/mikhail5545/wasmforge/internal/models/app/version"
	artifactmodel "github.com/mikhail5545/wasmforge/internal/models/storage/artifact"
	"github.com/mikhail5545/wasmforge/internal/storage/artifacts"
	"gorm.io/gorm"
)

type Service struct {
	db        *gorm.DB
	artifacts artifacts.Manager
}

func New(db *gorm.DB, artifactManager artifacts.Manager) *Service {
	return &Service{db: db, artifacts: artifactManager}
}

type CreateParams struct {
	Name        string        `json:"name"`
	Slug        string        `json:"slug"`
	Description *string       `json:"description"`
	ProjectID   uuid.UUID     `json:"project_id"`
	Type        appmodel.Type `json:"type"`
}

type UploadVersionParams struct {
	AppID      uuid.UUID
	Version    string
	Entrypoint string
	File       *multipart.FileHeader
}

func (s *Service) Create(ctx context.Context, params CreateParams) (*appmodel.App, error) {
	if params.ProjectID == uuid.Nil || params.Name == "" || params.Slug == "" {
		return nil, errors.New("name, slug, and project_id are required")
	}
	if params.Type != appmodel.TypeApp && params.Type != appmodel.TypePlugin {
		return nil, fmt.Errorf("invalid app type %q", params.Type)
	}
	model := &appmodel.App{Name: params.Name, Slug: params.Slug, Description: params.Description, ProjectID: params.ProjectID, Type: params.Type, Status: appmodel.StatusActive}
	if err := s.db.WithContext(ctx).Create(model).Error; err != nil {
		return nil, err
	}
	return model, nil
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (*appmodel.App, error) {
	var model appmodel.App
	if err := s.db.WithContext(ctx).First(&model, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &model, nil
}

func (s *Service) List(ctx context.Context, projectID *uuid.UUID) ([]appmodel.App, error) {
	db := s.db.WithContext(ctx).Order("created_at DESC")
	if projectID != nil {
		db = db.Where("project_id = ?", *projectID)
	}
	var models []appmodel.App
	return models, db.Find(&models).Error
}

func (s *Service) UploadVersion(ctx context.Context, params UploadVersionParams) (*versionmodel.AppVersion, error) {
	if s.artifacts == nil {
		return nil, errors.New("artifact manager is required")
	}
	if params.File == nil {
		return nil, errors.New("WASM file is required")
	}
	if _, err := semver.NewVersion(params.Version); err != nil {
		return nil, fmt.Errorf("invalid version: %w", err)
	}
	app, err := s.Get(ctx, params.AppID)
	if err != nil {
		return nil, err
	}
	role := artifactmodel.RolePlugin
	if app.Type == appmodel.TypeApp {
		role = artifactmodel.RoleApp
	}
	info, err := s.artifacts.UploadFromMultipart(ctx, artifacts.UploadFromMultipartParams{
		UploadName: app.Slug, Version: params.Version, Role: role, Entrypoint: params.Entrypoint,
		AppID: &app.ID, ProjectID: app.ProjectID, File: params.File, SizeBytes: params.File.Size,
	})
	if err != nil {
		return nil, err
	}
	version := &versionmodel.AppVersion{AppID: app.ID, Version: params.Version, ArtifactID: info.ID}
	if err := s.db.WithContext(ctx).Create(version).Error; err != nil {
		return nil, errors.Join(err, s.artifacts.Delete(ctx, info.ID))
	}
	return version, nil
}
