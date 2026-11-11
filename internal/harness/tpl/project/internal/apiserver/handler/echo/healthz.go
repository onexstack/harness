package handler

import (
	"log/slog"
	"time"

	"github.com/labstack/echo/v4"

	{{.Web.APIImportPath}}
)

// Healthz handles service health check requests.
func (h *Handler) Healthz(c echo.Context) error {
	slog.InfoContext(c.Request().Context(), "health check requested", "status", "healthy")
	return writeResponse(c, {{.M.APIAlias}}.HealthzResponse{
		Status:    {{.M.APIAlias}}.ServiceStatus_Healthy,
		Timestamp: time.Now().Format(time.RFC3339),
	}, nil)
}
