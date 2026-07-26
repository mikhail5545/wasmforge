package app

import (
	"context"
	"testing"

	"github.com/google/uuid"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestCreateGetAndListApps(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&appmodel.App{}))
	service := New(db, nil)
	projectID := uuid.New()
	created, err := service.Create(context.Background(), CreateParams{
		Name: "Header policy", Slug: "header-policy", ProjectID: projectID, Type: appmodel.TypePlugin,
	})
	require.NoError(t, err)

	loaded, err := service.Get(context.Background(), created.ID)
	require.NoError(t, err)
	assert.Equal(t, appmodel.TypePlugin, loaded.Type)

	items, err := service.List(context.Background(), &projectID)
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, created.ID, items[0].ID)
}

func TestCreateRejectsInvalidAppType(t *testing.T) {
	service := New(&gorm.DB{}, nil)
	_, err := service.Create(context.Background(), CreateParams{Name: "x", Slug: "x", ProjectID: uuid.New(), Type: "function"})
	require.ErrorContains(t, err, "invalid app type")
}
