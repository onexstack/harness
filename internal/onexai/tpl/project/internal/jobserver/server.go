{{- /* Unified server.go template for Job/MQ/MCP server types */ -}}
{{- $D := or .Job .MQ .MCP -}}
{{- $hasOptions := false -}}
{{- if and $D (or (eq $D.StorageType "mariadb") (eq $D.StorageType "postgresql") (eq $D.StorageType "sqlite") (eq $D.StorageType "redis") (eq $D.StorageType "mongo") (eq $D.StorageType "etcd") $D.Clients .MQ) -}}
    {{- $hasOptions = true -}}
{{- end -}}
package {{$D.Name}}

import (
	"context"
	"log/slog"
	"time"

	{{- if or (eq $D.StorageType "memory") (eq $D.StorageType "redis") (eq $D.StorageType "mongo") (eq $D.StorageType "etcd") }}
	"github.com/onexstack/onexstack/pkg/db"
	{{- end}}
	{{- if $hasOptions }}
	genericoptions "github.com/onexstack/onexstack/pkg/options"
	{{- end}}
	"github.com/onexstack/onexstack/pkg/server"
	"github.com/onexstack/onexstack/pkg/store/registry"
	"gorm.io/gorm"

	{{- if .Job }}
	"github.com/onexstack/onexstack/pkg/watch"
	{{- end}}

	{{- if .MQ }}
	"{{$.M.ModuleName}}/internal/{{$D.Name}}/handler"
	{{- end}}
	{{- if $D.WithOTel}}
	"{{$.M.ModuleName}}/internal/{{$D.Name}}/pkg/metrics"
	{{- end}}
)

const serviceName = "{{$D.BinaryName}}"

// Dependencies collects all components that need initialization but are not directly used
// by the main server struct during runtime (e.g., sidecar processes, cache warmers).
type Dependencies struct{}

// Config contains application-related configurations.
type Config struct {
	{{- if .Job }}
	WatchOptions  *watch.Options
	{{- else if .MQ }}
	ObservabilityOptions *genericoptions.ObservabilityOptions
	{{- if eq .MQ.MQFramework "kafka"}}
	KafkaOptions         *genericoptions.KafkaOptions
	{{- end}}
	{{- if eq .MQ.MQFramework "nsq"}}
	NSQOptions           *genericoptions.NSQOptions
	{{- end}}
	{{- if eq .MQ.MQFramework "rabbitmq"}}
	RabbitMQOptions      *genericoptions.RabbitMQOptions
	{{- end}}
	{{- else if .MCP }}
	// Transport selects the MCP wire transport: stdio, sse, or streamable-http.
	Transport string
	// Addr is the listen address used by the sse and streamable-http
	// transports. It is ignored when Transport is stdio.
	Addr string
	{{- end }}
	{{- if eq $D.StorageType "mariadb" }}
	MySQLOptions      *genericoptions.MySQLOptions
	{{- end}}
	{{- if eq $D.StorageType "postgresql" }}
	PostgreSQLOptions *genericoptions.PostgreSQLOptions
	{{- end}}
	{{- if eq $D.StorageType "sqlite" }}
	SQLiteOptions *genericoptions.SQLiteOptions
	{{- end}}
	{{- if eq $D.StorageType "redis" }}
	RedisOptions *genericoptions.RedisOptions
	{{- end}}
	{{- if eq $D.StorageType "mongo" }}
	MongoOptions *genericoptions.MongoOptions
	{{- end}}
	{{- if eq $D.StorageType "etcd" }}
	EtcdOptions *genericoptions.EtcdOptions
	{{- end}}
	{{- range $D.Clients }}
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
	DB           *gorm.DB
	Dependencies *Dependencies
	{{- if .MQ }}
	Handler      *handler.Handler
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
	{{- if $D.WithOTel}}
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

	// Block until the context is canceled (e.g., via SIGINT/SIGTERM).
	<-ctx.Done()

	slog.Info("shutting down server...")

	// Create a new context with a timeout to ensure graceful shutdown doesn't hang indefinitely.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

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
	slog.Info("initializing database connection", "type", "{{$D.StorageType}}")

	{{- if eq $D.StorageType "mariadb" }}
	dbInstance, err := cfg.MySQLOptions.NewDB()
	{{- end}}
	{{- if eq $D.StorageType "postgresql" }}
	dbInstance, err := cfg.PostgreSQLOptions.NewDB()
	{{- end}}
	{{- if eq $D.StorageType "sqlite" }}
	dbInstance, err := cfg.SQLiteOptions.NewDB()
	{{- end}}
	{{- if or (eq $D.StorageType "memory") (eq $D.StorageType "redis") (eq $D.StorageType "mongo") (eq $D.StorageType "etcd") }}
	// TODO: Retrieve the database path from configuration instead of hardcoding.
	dbInstance, err := db.NewInMemorySQLite("/tmp/{{$D.BinaryName}}.db")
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
