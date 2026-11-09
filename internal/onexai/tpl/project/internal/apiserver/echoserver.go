package {{.Web.Name}}

import (
	"context"
	"net/http"

	"github.com/labstack/echo/v4"
	echomw "github.com/labstack/echo/v4/middleware"
	"github.com/onexstack/onexstack/pkg/core"
	"github.com/onexstack/onexstack/pkg/server"
	{{- if .Web.WithOTel}}
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/contrib/instrumentation/github.com/labstack/echo/otelecho"
	{{- end}}

	"{{.M.ModuleName}}/internal/pkg/errno"
	mw "{{.M.ModuleName}}/internal/pkg/middleware/echo"
)

// echoServer implements the server.Server interface using the Echo framework.
type echoServer struct {
	srv server.Server
}

// Ensure *echoServer implements the server.Server interface.
var _ server.Server = (*echoServer)(nil)

// NewEchoServer initializes and returns a new HTTP server based on Echo.
// It returns the server.Server interface to abstract implementation details.
func (c *ServerConfig) NewEchoServer() (server.Server, error) {
	e := echo.New()

	e.Use(
		echomw.Recover(),
		mw.NoCache,
		mw.Cors(mw.DefaultCorsConfig()),
		mw.Secure,
		{{- if .Web.WithOTel}}
		otelecho.Middleware(serviceName, otelecho.WithSkipper(shouldRecordTelemetry)),
		mw.Context(),
		{{- end}}
	)

	c.InstallRESTAPI(e)

	httpsrv := server.NewHTTPServer(c.InsecureServingOptions, c.SecureServingOptions, e)

	return &echoServer{srv: httpsrv}, nil
}

// InstallRESTAPI registers all RESTful API routes to the engine.
func (c *ServerConfig) InstallRESTAPI(e *echo.Echo) {
	InstallGenericAPI(e)
	{{if .Web.WithHealthz}}
	e.GET("/healthz", c.Handler.Healthz)
	{{- end}}

	{{.M.APIVersion}} := e.Group("/{{.M.APIVersion}}")

	{{- if .Web.WithUser}}
	// Register user login and token refresh interfaces.
	// These two interfaces are relatively simple, so there is no API version.
	e.POST("/login", c.Handler.Login)
	// Note: The authentication middleware should be loaded before c.Handler.RefreshToken.
	e.PUT("/refresh-token", c.Handler.RefreshToken, mw.AuthnMiddleware(c.Retriever))

	authMiddlewares := []echo.MiddlewareFunc{mw.AuthnMiddleware(c.Retriever), mw.AuthzMiddleware(c.Authz)}
	c.Handler.ApplyTo({{.M.APIVersion}}, authMiddlewares...)
	{{- else}}
	c.Handler.ApplyTo({{.M.APIVersion}})
	{{- end}}
}

// InstallGenericAPI registers non-business logic routes such as metrics and 404 handlers.
func InstallGenericAPI(e *echo.Echo) {
	{{if .Web.WithOTel}}
	// Expose /metrics endpoint for Prometheus scraping.
	e.GET("/metrics", echo.WrapHandler(promhttp.HandlerFor(
		prometheus.DefaultGatherer,
		promhttp.HandlerOpts{
			EnableOpenMetrics: true,
		},
	)))
	{{- end}}

	// Register 404 handler.
	e.HTTPErrorHandler = func(err error, ctx echo.Context) {
		he, ok := err.(*echo.HTTPError)
		if !ok {
			e.DefaultHTTPErrorHandler(err, ctx)
			return
		}
		if he.Code == http.StatusNotFound {
			_ = ctx.JSON(errno.ErrPageNotFound.Code, core.ErrorResponse{
				Reason:  errno.ErrPageNotFound.Reason,
				Message: errno.ErrPageNotFound.Message,
			})
			return
		}
		e.DefaultHTTPErrorHandler(err, ctx)
	}
}

// Run starts the Echo server and returns when it stops, either gracefully or
// with an error.
func (s *echoServer) Run(ctx context.Context) error {
	return s.srv.Run(ctx)
}

// GracefulStop gracefully shuts down the server.
func (s *echoServer) GracefulStop(ctx context.Context) error {
	return s.srv.GracefulStop(ctx)
}

{{if .Web.WithOTel}}
// shouldRecordTelemetry filters out paths that shouldn't generate traces.
func shouldRecordTelemetry(c echo.Context) bool {
	return c.Request().URL.Path == "/metrics"
}
{{- end}}
