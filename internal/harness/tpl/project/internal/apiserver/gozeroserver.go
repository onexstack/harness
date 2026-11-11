package {{.Web.Name}}

import (
	"context"
	{{- if .Web.WithOTel}}
	"log/slog"
	"net/http"
	"os"
	{{- end}}

	{{- if .Web.WithUser}}
	"github.com/grpc-ecosystem/go-grpc-middleware/v2/interceptors"
	"github.com/grpc-ecosystem/go-grpc-middleware/v2/interceptors/selector"
	{{- end}}
	"github.com/onexstack/onexstack/pkg/server"
	genericvalidation "github.com/onexstack/onexstack/pkg/validation"
	"google.golang.org/grpc"
	{{- if .Web.WithOTel}}
	"github.com/gin-gonic/gin"
	genericmw "github.com/onexstack/onexstack/pkg/middleware/grpc"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	{{- end}}

	{{- if .Web.WithOTel}}
	"{{.M.ModuleName}}/internal/{{.Web.Name}}/pkg/metrics"
	{{- end}}
	{{.M.APIAlias}} "{{.M.ModuleName}}/pkg/api/{{.Web.Name}}/{{.M.APIVersion}}"
	mw "{{.M.ModuleName}}/internal/pkg/middleware/{{midpkg .Web.WebFramework}}"
)

// goZeroServer defines a go-zero gRPC server.
type goZeroServer struct {
	srv server.Server
	// stop is the graceful shutdown function.
	stop func(context.Context) error
}

// Ensure that *goZeroServer implements the server.Server interface.
var _ server.Server = (*goZeroServer)(nil)

// NewGoZeroServer creates and initializes a go-zero gRPC server.
func (c *ServerConfig) NewGoZeroServer() (*goZeroServer, error) {
	{{if .Web.WithOTel}}
	_ = metrics.Init("{{.Web.BinaryName}}")

	// Start Gin in a separate goroutine (Prometheus metrics endpoint)
	go func() {
		r := gin.Default()
		r.GET("/metrics", gin.WrapH(promhttp.HandlerFor(
			prometheus.DefaultGatherer,
			promhttp.HandlerOpts{
				EnableOpenMetrics: true,
			},
		)))
		slog.Info("start metrics server on %s", c.MetricsAddr)
		if err := r.Run(c.MetricsAddr); err != nil && err != http.ErrServerClosed {
			slog.Error("failed to start metrics server", "error", err)
			os.Exit(1)
		}
	}()
	{{- end}}

	// Configure gRPC server options, including interceptor chains.
	serverOptions := []grpc.ServerOption{
		{{- if .Web.WithOTel}}
		// Note the order of interceptors!
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		{{- end}}
		grpc.ChainUnaryInterceptor(
			// Request ID interceptor.
			mw.RequestIDInterceptor(),
			{{- if .Web.WithUser}}
			// 认证拦截器
			selector.UnaryServerInterceptor(mw.AuthnInterceptor(c.Retriever), NewAuthnWhiteListMatcher()),
			// 授权拦截器
			selector.UnaryServerInterceptor(mw.AuthzInterceptor(c.Authz), NewAuthzWhiteListMatcher()),
			{{- end}}
			// Default value setting interceptor.
			mw.DefaulterInterceptor(),
			//.D validation interceptor.
			mw.ValidatorInterceptor(genericvalidation.NewValidator(c.Validator)),
			{{- if .Web.WithOTel}}
			genericmw.Observability(),
			mw.Context(),
			{{- end}}
		),
	}

	// Create the gRPC server.
	grpcsrv, err := server.NewGRPCServer(
		c.GRPCOptions,
			&c.SecureServingOptions.TLSOptions,
		serverOptions,
		func() (func(s grpc.ServiceRegistrar), string) {
			return func(s grpc.ServiceRegistrar) {
				{{.M.APIAlias}}.Register{{.Web.GRPCServiceName}}Server(s, c.Handler)
			}, {{.M.APIAlias}}.{{.Web.GRPCServiceName}}_ServiceDesc.ServiceName
		},
	)
	if err != nil {
		return nil, err
	}

	return &goZeroServer{
		srv: grpcsrv,
		stop: func(ctx context.Context) error {
			return grpcsrv.GracefulStop(ctx)
		},
	}, nil
}

// Run starts the gRPC server and blocks until it stops.
func (s *goZeroServer) Run(ctx context.Context) error {
	return s.srv.Run(ctx)
}

// GracefulStop gracefully stops the gRPC server.
func (s *goZeroServer) GracefulStop(ctx context.Context) error {
	return s.stop(ctx)
}

{{- if .Web.WithUser}}
// NewAuthnWhiteListMatcher creates an authentication whitelist matcher.
func NewAuthnWhiteListMatcher() selector.Matcher {
	whitelist := map[string]struct{}{
		{{- if .Web.WithHealthz}}
		{{.M.APIAlias}}.{{.Web.GRPCServiceName}}_Healthz_FullMethodName:    {},
		{{- end}}
		{{.M.APIAlias}}.{{.Web.GRPCServiceName}}_CreateUser_FullMethodName: {},
		{{.M.APIAlias}}.{{.Web.GRPCServiceName}}_Login_FullMethodName:      {},
	}
	return selector.MatchFunc(func(ctx context.Context, call interceptors.CallMeta) bool {
		_, ok := whitelist[call.FullMethod()]
		return !ok
	})
}

// NewAuthzWhiteListMatcher creates an authorization whitelist matcher.
func NewAuthzWhiteListMatcher() selector.Matcher {
	whitelist := map[string]struct{}{
		{{- if .Web.WithHealthz}}
		{{.M.APIAlias}}.{{.Web.GRPCServiceName}}_Healthz_FullMethodName:    {},
		{{- end}}
		{{.M.APIAlias}}.{{.Web.GRPCServiceName}}_CreateUser_FullMethodName: {},
		{{.M.APIAlias}}.{{.Web.GRPCServiceName}}_Login_FullMethodName:      {},
	}
	return selector.MatchFunc(func(ctx context.Context, call interceptors.CallMeta) bool {
		_, ok := whitelist[call.FullMethod()]
		return !ok
	})
}
{{- end}}
