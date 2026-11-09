package handler

import (
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v2"

	{{.Web.APIImportPath}}
)

// Healthz handles service health check requests.
func (h *Handler) Healthz(c *fiber.Ctx) error {
	slog.InfoContext(c.UserContext(), "health check requested", "status", "healthy")
	return writeResponse(c, {{.M.APIAlias}}.HealthzResponse{
		Status:    {{.M.APIAlias}}.ServiceStatus_Healthy,
		Timestamp: time.Now().Format(time.RFC3339),
	}, nil)
}
