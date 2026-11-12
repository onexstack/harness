package {{.Web.Name}}

import (
	"context"
	"log/slog"
    "time"

    {{- if or (eq .Web.StorageType "memory") (eq .Web.StorageType "redis") (eq .Web.StorageType "mongo") (eq .Web.StorageType "etcd") }}
	"github.com/onexstack/onexstack/pkg/db"
	{{- end}}
	{{- if eq .Web.WebFramework "onexmesh" }}
	onexmeshoptions "github.com/onexstack/onexmesh/pkg/options"
	{{- end}}
	{{- if or (ne .Web.WebFramework "onexmesh") (ne .Web.StorageType "memory") (and .Web.ServiceRegistry (ne .Web.ServiceRegistry "none")) .Web.Clients }}
	genericoptions "github.com/onexstack/onexstack/pkg/options"
	{{- end}}
	"github.com/onexstack/onexstack/pkg/server"
	"github.com/onexstack/onexstack/pkg/store/registry"
	"gorm.io/gorm"
    {{- if .Web.WithUser}}
	"github.com/onexstack/onexstack/pkg/authz"
	"github.com/onexstack/onexstack/pkg/store/where"
	"github.com/onexstack/onexstack/pkg/token"
	{{- end}}

	"{{.M.ModuleName}}/internal/{{.Web.Name}}/handler"
    {{- if isRPC .Web.WebFramework }}
	"{{.M.ModuleName}}/internal/{{.Web.Name}}/pkg/validation"
    {{- end}}
    {{- if .Web.WithUser}}
	"{{.M.ModuleName}}/internal/pkg/contextx"
	"{{.M.ModuleName}}/internal/pkg/known"
	mw "{{.M.ModuleName}}/internal/pkg/middleware/{{midpkg .Web.WebFramework}}"
	{{- end}}
	{{- if .Web.WithOTel}}
    "{{.M.ModuleName}}/internal/{{.Web.Name}}/pkg/metrics"
    {{- end}}
)

const serviceName = "{{.Web.BinaryName}}"

// Dependencies collects all components that need initialization but are not directly used
// by the main server struct during runtime (e.g., sidecar processes, cache warmers).
type Dependencies struct{}

// Config contains application-related configurations.
type Config struct {
    {{- if .Web.WithUser}}
    JWTKey            string
    Expiration        time.Duration
    {{- end}}
	{{- if eq .Web.WebFramework "onexmesh" }}
	MeshOptions *onexmeshoptions.ServerOptions
	{{- else}}
	SecureServingOptions   *genericoptions.SecureServingOptions
	{{- if hasHTTP .Web.WebFramework }}
	InsecureServingOptions *genericoptions.InsecureServingOptions
	{{- end}}
	{{- if isRPC .Web.WebFramework }}
	GRPCOptions       *genericoptions.GRPCOptions
    {{- if .Web.WithOTel}}
	MetricsAddr string
    {{- end}}
	{{- end}}
	{{- end}}
	{{- if eq .Web.StorageType "mariadb" }}
	MySQLOptions      *genericoptions.MySQLOptions
	{{- end}}
	{{- if eq .Web.StorageType "postgresql" }}
	PostgreSQLOptions *genericoptions.PostgreSQLOptions
	{{- end}}
	{{- if eq .Web.StorageType "sqlite" }}
	SQLiteOptions *genericoptions.SQLiteOptions
	{{- end}}
	{{- if eq .Web.StorageType "redis" }}
	RedisOptions *genericoptions.RedisOptions
	{{- end}}
	{{- if eq .Web.StorageType "mongo" }}
	MongoOptions *genericoptions.MongoOptions
	{{- end}}
	{{- if eq .Web.StorageType "etcd" }}
	EtcdOptions *genericoptions.EtcdOptions
	{{- end}}
	{{- if eq .Web.ServiceRegistry "polaris" }}
    PolarisOptions *genericoptions.PolarisOptions
	{{- end}}
	{{- if and (ne .Web.ServiceRegistry "none") (ne .Web.ServiceRegistry "polaris") }}
    {{ registryKind .Web.ServiceRegistry }}Options *genericoptions.{{ registryKind .Web.ServiceRegistry }}Options
	{{- end}}
	{{- range .Web.Clients }}
	{{. | kind}}Options *genericoptions.RestyOptions	
	{{- end}}
}

// Server represents the web server and its background workers.
type Server struct {
    cfg         *ServerConfig
    srv         server.Server
}

// ServerConfig contains the core dependencies and configurations of the server.
type ServerConfig struct {
	*Config
    Dependencies *Dependencies
    Handler      *handler.Handler
    {{- if isRPC .Web.WebFramework }}
    Validator    *validation.Validator
    {{- end}}
    {{- if .Web.WithUser}}
    Retriever mw.UserRetriever
    Authz     *authz.Authz
	{{- end}}
}

// New creates and returns a new Server instance.
func (cfg *Config) New(ctx context.Context) (*Server, error) {
    // Create the core server instance using dependency injection.
    // This relies on the wire-generated NewServer function.
    s, err := NewServer(ctx, cfg)
    if err != nil {
        return nil, err
    }

    return s.Prepare(ctx)
}

// Prepare performs post-initialization tasks such as registering subscribers.
func (s *Server) Prepare(ctx context.Context) (*Server, error) {
    {{- if .Web.WithUser}}
	where.RegisterTenant("user_id", func(ctx context.Context) string {
	    return contextx.UserID(ctx)
	})

    // 初始化 token 包的签名密钥、认证 Key 及 Token 默认过期时间
    token.Init(s.cfg.JWTKey, token.WithIdentityKey(string(known.XUserID)), token.WithExpiration(s.cfg.Expiration), token.WithCommonSkipPaths())
	{{- end}}

	{{- if .Web.WithOTel}}
	_ = metrics.Init(serviceName)
	{{- end}}
    return s, nil
}

// Run starts the server and listens for termination signals.
// It gracefully shuts down the server upon receiving a termination signal from the context.
func (s *Server) Run(ctx context.Context) error {
	// Start the HTTP/gRPC server in a background goroutine, capturing its error.
	errCh := make(chan error, 1)
	go func() {
		errCh <- s.srv.Run(ctx)
	}()

	{{- if eq .Web.ServiceRegistry "polaris" }}
	if err := s.cfg.PolarisOptions.Register(); err != nil {
		slog.Error("polaris register failed", "error", err)
		return err
	}
	{{- end}}
	{{- if and (ne .Web.ServiceRegistry "none") (ne .Web.ServiceRegistry "polaris") }}
	if err := s.cfg.{{ registryKind .Web.ServiceRegistry }}Options.Register(); err != nil {
		slog.Error("{{ .Web.ServiceRegistry }} register failed", "error", err)
		return err
	}
	{{- end}}

	// Block until the context is canceled (e.g., via SIGINT/SIGTERM).
	<-ctx.Done()

	slog.Info("shutting down server...")

    // Create a new context with a timeout to ensure graceful shutdown doesn't hang indefinitely.
    shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()

	{{- if eq .Web.ServiceRegistry "polaris" }}
	// Deregister from Polaris first (stop heartbeats)
	if err := s.cfg.PolarisOptions.Deregister(); err != nil {
		slog.Error("failed to deregister Polaris service", "error", err)
	}
	{{- end}}
	{{- if and (ne .Web.ServiceRegistry "none") (ne .Web.ServiceRegistry "polaris") }}
	// Deregister from {{ .Web.ServiceRegistry }} first
	if err := s.cfg.{{ registryKind .Web.ServiceRegistry }}Options.Deregister(); err != nil {
		slog.Error("failed to deregister {{ .Web.ServiceRegistry }} service", "error", err)
	}
	{{- end}}

    // Trigger graceful shutdown for all components.
	if err := s.srv.GracefulStop(shutdownCtx); err != nil {
		slog.Error("failed to gracefully stop server", "err", err)
	}

	slog.Info("server exited successfully")

	// Return the server's own error (nil on graceful shutdown).
	return <-errCh
}

// NewDB creates and returns a *gorm.DB instance for database operations.
func (cfg *Config) NewDB() (*gorm.DB, error) {
	slog.Info("initializing database connection", "type", "{{.Web.StorageType}}")

	{{- if eq .Web.StorageType "mariadb" }}
	dbInstance, err := cfg.MySQLOptions.NewDB()
	{{- end}}
	{{- if eq .Web.StorageType "postgresql" }}
	dbInstance, err := cfg.PostgreSQLOptions.NewDB()
	{{- end}}
	{{- if eq .Web.StorageType "sqlite" }}
	dbInstance, err := cfg.SQLiteOptions.NewDB()
	{{- end}}
	{{- if or (eq .Web.StorageType "memory") (eq .Web.StorageType "redis") (eq .Web.StorageType "mongo") (eq .Web.StorageType "etcd") }}
	// TODO: Retrieve the database path from configuration instead of hardcoding.
	dbInstance, err := db.NewInMemorySQLite("/tmp/{{.Web.BinaryName}}.db")
	{{- end}}
	if err != nil {
		slog.Error("failed to create database connection", "error", err)
		return nil, err
	}

	// Automatically migrate database schema
	if err := registry.Migrate(dbInstance); err != nil {
		slog.Error("failed to migrate database schema", "error", err)
		return nil, err
	}

	return dbInstance, nil
}
