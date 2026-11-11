package {{.MQ.Name}}

import (
	"context"
	"log/slog"

	genericoptions "github.com/onexstack/onexstack/pkg/options"
	"github.com/onexstack/onexstack/pkg/server"

	"{{.M.ModuleName}}/internal/pkg/rabbitmq"
)

// mqServer implements the server.Server interface using the rabbitmq framework.
type mqServer struct {
	engine *rabbitmq.Engine
	obs    *genericoptions.ObservabilityOptions
}

// Ensure *mqServer implements the server.Server interface.
var _ server.Server = (*mqServer)(nil)

// NewMQServer initializes and returns a new MQ server based on rabbitmq.
func (c *ServerConfig) NewMQServer() (server.Server, error) {
	engine, err := rabbitmq.NewEngine(rabbitmq.Config{
		URL:          c.RabbitMQOptions.URL,
		Exchange:     c.RabbitMQOptions.Exchange,
		ExchangeType: c.RabbitMQOptions.ExchangeType,
		DialTimeout:  c.RabbitMQOptions.Timeout,
	})
	if err != nil {
		slog.Error("failed to create rabbitmq engine", "error", err)
		return nil, err
	}

	c.Handler.ApplyTo(engine)

	return &mqServer{engine: engine, obs: c.ObservabilityOptions}, nil
}

// Run starts the RabbitMQ server and blocks until it stops.
func (s *mqServer) Run(ctx context.Context) error {
	go s.obs.Serve()
	s.engine.Start(ctx)
	return nil
}

// GracefulStop gracefully shuts down the server.
func (s *mqServer) GracefulStop(ctx context.Context) error {
	s.engine.Stop()
	return nil
}
