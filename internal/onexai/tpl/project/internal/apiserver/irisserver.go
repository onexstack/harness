package {{.Web.Name}}

import (
	"context"

	"github.com/kataras/iris/v12"
	"github.com/kataras/iris/v12/middleware/recover"
	"github.com/onexstack/onexstack/pkg/core"
	"github.com/onexstack/onexstack/pkg/server"
	{{- if .Web.WithOTel}}
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	{{- end}}

	"{{.M.ModuleName}}/internal/pkg/errno"
	mw "{{.M.ModuleName}}/internal/pkg/middleware/iris"
)

// irisServer implements the server.Server interface using the Iris framework.
type irisServer struct {
	srv server.Server
}

// Ensure *irisServer implements the server.Server interface.
var _ server.Server = (*irisServer)(nil)

// NewIrisServer initializes and returns a new HTTP server based on Iris.
// It returns the server.Server interface to abstract implementation details.
func (c *ServerConfig) NewIrisServer() (server.Server, error) {
	app := iris.New()

	app.Use(
		recover.New(),
		mw.NoCache,
		mw.Cors(mw.DefaultCorsConfig()),
		mw.Secure,
		{{- if .Web.WithOTel}}
		mw.Context(),
		{{- end}}
	)

	c.InstallRESTAPI(app)

	httpsrv := server.NewHTTPServer(c.InsecureServingOptions, c.SecureServingOptions, app.Router)

	return &irisServer{srv: httpsrv}, nil
}

// InstallRESTAPI registers all RESTful API routes to the app.
func (c *ServerConfig) InstallRESTAPI(app *iris.Application) {
	InstallGenericAPI(app)
	{{if .Web.WithHealthz}}
	app.Get("/healthz", c.Handler.Healthz)
	{{- end}}

	{{.M.APIVersion}} := app.Party("/{{.M.APIVersion}}")

	{{- if .Web.WithUser}}
	// Register user login and token refresh interfaces.
	// These two interfaces are relatively simple, so there is no API version.
	app.Post("/login", c.Handler.Login)
	// Note: The authentication middleware should be loaded before c.Handler.RefreshToken.
	app.Put("/refresh-token", mw.AuthnMiddleware(c.Retriever), c.Handler.RefreshToken)

	authMiddlewares := []iris.Handler{mw.AuthnMiddleware(c.Retriever), mw.AuthzMiddleware(c.Authz)}
	c.Handler.ApplyTo({{.M.APIVersion}}, authMiddlewares...)
	{{- else}}
	c.Handler.ApplyTo({{.M.APIVersion}})
	{{- end}}
}

// InstallGenericAPI registers non-business logic routes such as metrics and 404 handlers.
func InstallGenericAPI(app *iris.Application) {
	{{if .Web.WithOTel}}
	// Expose /metrics endpoint for Prometheus scraping.
	app.Get("/metrics", iris.FromStd(promhttp.HandlerFor(
		prometheus.DefaultGatherer,
		promhttp.HandlerOpts{
			EnableOpenMetrics: true,
		},
	)))
	{{- end}}

	// Register 404 handler.
	app.OnErrorCode(iris.StatusNotFound, func(ctx iris.Context) {
		errx := errno.ErrPageNotFound
		ctx.StopWithJSON(errx.Code, core.ErrorResponse{
			Reason:  errx.Reason,
			Message: errx.Message,
		})
	})
}

// Run starts the Iris server and returns when it stops, either gracefully or
// with an error.
func (s *irisServer) Run(ctx context.Context) error {
	return s.srv.Run(ctx)
}

// GracefulStop gracefully shuts down the server.
func (s *irisServer) GracefulStop(ctx context.Context) error {
	return s.srv.GracefulStop(ctx)
}
