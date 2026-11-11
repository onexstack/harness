package {{.Web.Name}}

import (
	"context"
	"log/slog"

	"github.com/gofiber/adaptor/v2"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/onexstack/onexstack/pkg/core"
	"github.com/onexstack/onexstack/pkg/server"
	{{- if .Web.WithOTel}}
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/gofiber/contrib/otelfiber/v2"
	{{- end}}

	"{{.M.ModuleName}}/internal/pkg/errno"
	mw "{{.M.ModuleName}}/internal/pkg/middleware/fiber"
)

// fiberServer implements the server.Server interface using the Fiber framework.
type fiberServer struct {
	app  *fiber.App
	addr string
}

// Ensure *fiberServer implements the server.Server interface.
var _ server.Server = (*fiberServer)(nil)

// NewFiberServer initializes and returns a new HTTP server based on Fiber.
// It returns the server.Server interface to abstract implementation details.
func (c *ServerConfig) NewFiberServer() (server.Server, error) {
	app := fiber.New()

	app.Use(
		recover.New(),
		mw.NoCache,
		mw.Cors(mw.DefaultCorsConfig()),
		mw.Secure,
		{{- if .Web.WithOTel}}
		otelfiber.Middleware(),
		mw.Context(),
		{{- end}}
	)

	c.InstallRESTAPI(app)

	return &fiberServer{app: app, addr: c.InsecureServingOptions.Addr}, nil
}

// InstallRESTAPI registers all RESTful API routes to the app.
func (c *ServerConfig) InstallRESTAPI(app *fiber.App) {
	InstallGenericAPI(app)
	{{if .Web.WithHealthz}}
	app.Get("/healthz", c.Handler.Healthz)
	{{- end}}

	{{.M.APIVersion}} := app.Group("/{{.M.APIVersion}}")

	{{- if .Web.WithUser}}
	// Register user login and token refresh interfaces.
	// These two interfaces are relatively simple, so there is no API version.
	app.Post("/login", c.Handler.Login)
	// Note: The authentication middleware should be loaded before c.Handler.RefreshToken.
	app.Put("/refresh-token", mw.AuthnMiddleware(c.Retriever), c.Handler.RefreshToken)

	authMiddlewares := []fiber.Handler{mw.AuthnMiddleware(c.Retriever), mw.AuthzMiddleware(c.Authz)}
	c.Handler.ApplyTo({{.M.APIVersion}}, authMiddlewares...)
	{{- else}}
	c.Handler.ApplyTo({{.M.APIVersion}})
	{{- end}}
}

// InstallGenericAPI registers non-business logic routes such as metrics and 404 handlers.
func InstallGenericAPI(app *fiber.App) {
	{{if .Web.WithOTel}}
	// Expose /metrics endpoint for Prometheus scraping.
	app.Get("/metrics", adaptor.HTTPHandler(promhttp.HandlerFor(
		prometheus.DefaultGatherer,
		promhttp.HandlerOpts{
			EnableOpenMetrics: true,
		},
	)))
	{{- end}}

	// Register 404 handler.
	app.Use(func(c *fiber.Ctx) error {
		errx := errno.ErrPageNotFound
		return c.Status(errx.Code).JSON(core.ErrorResponse{
			Reason:  errx.Reason,
			Message: errx.Message,
		})
	})
}

// Run starts the Fiber server and blocks until it stops.
func (s *fiberServer) Run(ctx context.Context) error {
	{{- if .Web.WithOTel}}
	slog.Info("start fiber server", "addr", s.addr)
	{{- end}}
	if err := s.app.Listen(s.addr); err != nil {
		slog.Error("failed to start fiber server", "error", err)
		return err
	}
	return nil
}

// GracefulStop gracefully shuts down the server.
func (s *fiberServer) GracefulStop(ctx context.Context) error {
	if err := s.app.ShutdownWithContext(ctx); err != nil {
		slog.Error("failed to shutdown fiber server", "error", err)
		return err
	}
	return nil
}
