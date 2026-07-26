package app

import (
	"encoding/json"
	"net/http"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	appservice "github.com/mikhail5545/wasmforge/internal/services/app"
)

type Handler struct{ service *appservice.Service }

func New(service *appservice.Service) *Handler { return &Handler{service: service} }

func (h *Handler) Create(c *echo.Context) error {
	var params appservice.CreateParams
	if err := c.Bind(&params); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid app payload")
	}
	model, err := h.service.Create(c.Request().Context(), params)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, map[string]any{"app": model})
}

func (h *Handler) Get(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid app ID")
	}
	model, err := h.service.Get(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"app": model})
}

func (h *Handler) List(c *echo.Context) error {
	var projectID *uuid.UUID
	if raw := c.QueryParam("project_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "invalid project ID")
		}
		projectID = &id
	}
	models, err := h.service.List(c.Request().Context(), projectID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"apps": models})
}

func (h *Handler) UploadVersion(c *echo.Context) error {
	appID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid app ID")
	}
	file, err := c.FormFile("wasm_file")
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "missing wasm_file")
	}
	metadata := struct {
		Version    string `json:"version"`
		Entrypoint string `json:"entrypoint"`
	}{}
	if err := json.Unmarshal([]byte(c.FormValue("metadata")), &metadata); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid metadata")
	}
	version, err := h.service.UploadVersion(c.Request().Context(), appservice.UploadVersionParams{AppID: appID, Version: metadata.Version, Entrypoint: metadata.Entrypoint, File: file})
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, map[string]any{"version": version})
}
