package handler

import (
	"log/slog"
	"time"

	"github.com/kataras/iris/v12"

	{{.Web.APIImportPath}}
)

// Healthz handles service health check requests.
func (h *Handler) Healthz(ctx iris.Context) {
	slog.InfoContext(ctx.Request().Context(), "health check requested", "status", "healthy")
	writeResponse(ctx, {{.M.APIAlias}}.HealthzResponse{
		Status:    {{.M.APIAlias}}.ServiceStatus_Healthy,
		Timestamp: time.Now().Format(time.RFC3339),
	}, nil)
}
