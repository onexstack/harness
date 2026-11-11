package {{.MQ.Name}}

import (
	"context"
	"log/slog"

	genericoptions "github.com/onexstack/onexstack/pkg/options"
	"github.com/onexstack/onexstack/pkg/server"

	"{{.M.ModuleName}}/internal/pkg/nsq"
)

// mqServer implements the server.Server interface using the nsq framework.
type mqServer struct {
	engine *nsq.Engine
	obs    *genericoptions.ObservabilityOptions
}

// Ensure *mqServer implements the server.Server interface.
var _ server.Server = (*mqServer)(nil)

// NewMQServer initializes and returns a new MQ server based on nsq.
func (c *ServerConfig) NewMQServer() (server.Server, error) {
	engine, err := nsq.NewEngine(nsq.Config{
		NSQDAddr:    c.NSQOptions.NSQDAddr,
		LookupdAddr: c.NSQOptions.LookupdAddr,
		Channel:     c.NSQOptions.Channel,
		MaxInFlight: c.NSQOptions.MaxInFlight,
		DialTimeout: c.NSQOptions.Timeout,
	})
	if err != nil {
		slog.Error("failed to create nsq engine", "error", err)
		return nil, err
	}

	c.Handler.ApplyTo(engine)

	return &mqServer{engine: engine, obs: c.ObservabilityOptions}, nil
}

// Run starts the NSQ server and blocks until it stops.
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
