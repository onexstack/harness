package handler

import (
	"context"
	"log/slog"
	"time"

	"github.com/cloudwego/hertz/pkg/app"

	{{.Web.APIImportPath}}
)

// Healthz handles service health check requests.
func (h *Handler) Healthz(c context.Context, ctx *app.RequestContext) {
	slog.InfoContext(c, "health check requested", "status", "healthy")
	writeResponse(ctx, {{.M.APIAlias}}.HealthzResponse{
		Status:    {{.M.APIAlias}}.ServiceStatus_Healthy,
		Timestamp: time.Now().Format(time.RFC3339),
	}, nil)
}
