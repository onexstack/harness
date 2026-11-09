package {{.Web.Name}}

import (
	"context"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/hlog"
	"github.com/onexstack/onexstack/pkg/core"
	onexserver "github.com/onexstack/onexstack/pkg/server"
	{{- if .Web.WithOTel}}
	"github.com/cloudwego/hertz/pkg/common/adaptor"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	{{- end}}

	"{{.M.ModuleName}}/internal/pkg/errno"
	mw "{{.M.ModuleName}}/internal/pkg/middleware/hertz"
)

// hertzServer implements the server.Server interface using the Hertz framework.
type hertzServer struct {
	h *server.Hertz
}

// Ensure *hertzServer implements the server.Server interface.
var _ onexserver.Server = (*hertzServer)(nil)

// NewHertzServer initializes and returns a new HTTP server based on Hertz.
// It returns the server.Server interface to abstract implementation details.
func (c *ServerConfig) NewHertzServer() (onexserver.Server, error) {
	h := server.Default(server.WithHostPorts(c.InsecureServingOptions.Addr))

	h.Use(
		mw.NoCache,
		mw.Cors(mw.DefaultCorsConfig()),
		mw.Secure,
		{{- if .Web.WithOTel}}
		mw.Context(),
		{{- end}}
	)

	c.InstallRESTAPI(h)

	return &hertzServer{h: h}, nil
}

// InstallRESTAPI registers all RESTful API routes to the engine.
func (c *ServerConfig) InstallRESTAPI(h *server.Hertz) {
	InstallGenericAPI(h)
	{{if .Web.WithHealthz}}
	h.GET("/healthz", c.Handler.Healthz)
	{{- end}}

	{{.M.APIVersion}} := h.Group("/{{.M.APIVersion}}")

	{{- if .Web.WithUser}}
	// Register user login and token refresh interfaces.
	// These two interfaces are relatively simple, so there is no API version.
	h.POST("/login", c.Handler.Login)
	// Note: The authentication middleware should be loaded before c.Handler.RefreshToken.
	h.PUT("/refresh-token", mw.AuthnMiddleware(c.Retriever), c.Handler.RefreshToken)

	authMiddlewares := []app.HandlerFunc{mw.AuthnMiddleware(c.Retriever), mw.AuthzMiddleware(c.Authz)}
	c.Handler.ApplyTo({{.M.APIVersion}}, authMiddlewares...)
	{{- else}}
	c.Handler.ApplyTo({{.M.APIVersion}})
	{{- end}}
}

// InstallGenericAPI registers non-business logic routes such as metrics and the 404 handler.
func InstallGenericAPI(h *server.Hertz) {
	{{if .Web.WithOTel}}
	// Expose /metrics endpoint for Prometheus scraping.
	h.GET("/metrics", adaptor.HertzHandler(promhttp.HandlerFor(
		prometheus.DefaultGatherer,
		promhttp.HandlerOpts{
			EnableOpenMetrics: true,
		},
	)))
	{{- end}}

	// Register 404 handler.
	h.NoRoute(func(c context.Context, ctx *app.RequestContext) {
		errx := errno.ErrPageNotFound
		ctx.JSON(errx.Code, core.ErrorResponse{
			Reason:  errx.Reason,
			Message: errx.Message,
		})
	})
}

// Run starts the Hertz server and blocks until it stops.
func (s *hertzServer) Run(ctx context.Context) error {
	if err := s.h.Run(); err != nil {
		hlog.SystemLogger().Errorf("failed to run hertz server: %v", err)
		return err
	}
	return nil
}

// GracefulStop gracefully shuts down the server.
func (s *hertzServer) GracefulStop(ctx context.Context) error {
	if err := s.h.Shutdown(ctx); err != nil {
		hlog.SystemLogger().Errorf("failed to shutdown hertz server: %v", err)
		return err
	}
	return nil
}
