package deployment

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	deploymentmodel "github.com/mikhail5545/wasmforge/internal/models/deployment"
	deploymentservice "github.com/mikhail5545/wasmforge/internal/services/deployment"
)

type Handler struct{ service *deploymentservice.Service }

func New(service *deploymentservice.Service) *Handler { return &Handler{service: service} }

func (h *Handler) Create(c *echo.Context) error {
	var model deploymentmodel.Deployment
	if err := c.Bind(&model); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid deployment payload")
	}
	if err := h.service.Create(c.Request().Context(), &model); err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, map[string]any{"deployment": model})
}

func (h *Handler) List(c *echo.Context) error {
	routeID, err := uuid.Parse(c.QueryParam("route_id"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "valid route_id is required")
	}
	models, err := h.service.ListByRoute(c.Request().Context(), routeID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"deployments": models})
}

func (h *Handler) Update(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid deployment ID")
	}
	var model deploymentmodel.Deployment
	if err := c.Bind(&model); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid deployment payload")
	}
	revision, err := h.service.Update(c.Request().Context(), id, &model)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"deployment": model, "revision": revision})
}

func (h *Handler) Enable(c *echo.Context) error  { return h.setEnabled(c, true) }
func (h *Handler) Disable(c *echo.Context) error { return h.setEnabled(c, false) }
func (h *Handler) setEnabled(c *echo.Context, enabled bool) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid deployment ID")
	}
	if err := h.service.SetEnabled(c.Request().Context(), id, enabled); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
func (h *Handler) Delete(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid deployment ID")
	}
	if err := h.service.Delete(c.Request().Context(), id); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *Handler) Revisions(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid deployment ID")
	}
	revisions, err := h.service.ListRevisions(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"revisions": revisions})
}

func (h *Handler) Rollback(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid deployment ID")
	}
	var request struct {
		Revision uint64 `json:"revision"`
	}
	if err := c.Bind(&request); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid rollback payload")
	}
	if request.Revision == 0 {
		return echo.NewHTTPError(http.StatusBadRequest, "revision must be greater than zero")
	}
	revision, err := h.service.Rollback(c.Request().Context(), id, request.Revision)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"revision": revision})
}
