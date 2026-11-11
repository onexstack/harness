package rabbitmq

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/onexstack/onexstack/pkg/logger"
	sloglogger "github.com/onexstack/onexstack/pkg/logger/slog"
	amqp "github.com/rabbitmq/amqp091-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// HandlerFunc defines the function signature for processing messages of a specific routing key.
type HandlerFunc func(ctx context.Context, delivery amqp.Delivery) error

// Config holds the connection parameters used to build the RabbitMQ channel.
type Config struct {
	URL          string
	Exchange     string
	ExchangeType string
	DialTimeout  time.Duration
}

// Engine is a generic RabbitMQ consumer engine that declares one queue per
// registered routing key and dispatches messages to the matching handler.
type Engine struct {
	cfg      Config
	conn     *amqp.Connection
	channel  *amqp.Channel
	tracer   trace.Tracer
	handlers map[string]HandlerFunc
	mu       sync.RWMutex
	logger   logger.Logger
	wg       sync.WaitGroup
	stopChan chan struct{}
}

// Option defines the functional option pattern for configuring the Engine.
type Option func(*Engine)

// WithLogger allows providing a custom logger.Logger.
func WithLogger(customLogger logger.Logger) Option {
	return func(e *Engine) {
		if customLogger != nil {
			e.logger = customLogger
		}
	}
}

// WithTracer allows providing a custom OTEL Tracer.
func WithTracer(tracer trace.Tracer) Option {
	return func(e *Engine) {
		if tracer != nil {
			e.tracer = tracer
		}
	}
}

// NewEngine initializes the engine and establishes the connection and channel.
func NewEngine(cfg Config, opts ...Option) (*Engine, error) {
	e := &Engine{
		cfg:      cfg,
		handlers: make(map[string]HandlerFunc),
		logger:   sloglogger.Default(),
		tracer:   otel.Tracer("rabbitmq-consumer-engine"),
		stopChan: make(chan struct{}),
	}
	for _, opt := range opts {
		opt(e)
	}

	conn, err := amqp.DialConfig(cfg.URL, amqp.Config{
		Dial: func(network, addr string) (net.Conn, error) {
			return net.DialTimeout(network, addr, cfg.DialTimeout)
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to dial RabbitMQ: %w", err)
	}
	channel, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("failed to open RabbitMQ channel: %w", err)
	}
	e.conn = conn
	e.channel = channel

	if cfg.Exchange != "" {
		if err := channel.ExchangeDeclare(cfg.Exchange, cfg.ExchangeType, true, false, false, false, nil); err != nil {
			_ = channel.Close()
			_ = conn.Close()
			return nil, fmt.Errorf("failed to declare exchange: %w", err)
		}
	}

	return e, nil
}

// Register dynamically registers a routing key and its handler function with the engine.
func (e *Engine) Register(routingKey string, handler HandlerFunc) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if _, exists := e.handlers[routingKey]; exists {
		e.logger.Warn("Overwriting handler for routing key", "routing_key", routingKey)
	}
	e.handlers[routingKey] = handler
	e.logger.Info("Registered handler for routing key", "routing_key", routingKey)
}

// Start declares a queue per registered routing key and consumes messages,
// blocking until ctx is canceled or Stop is called.
func (e *Engine) Start(ctx context.Context) error {
	e.mu.RLock()
	keys := make([]string, 0, len(e.handlers))
	for key := range e.handlers {
		keys = append(keys, key)
	}
	e.mu.RUnlock()

	for _, key := range keys {
		if err := e.startConsumer(ctx, key); err != nil {
			return err
		}
	}

	e.logger.Info("RabbitMQ consumer engine started", "routing_keys", len(keys))

	select {
	case <-ctx.Done():
		e.logger.Info("Consuming stopped", "reason", "context canceled")
	case <-e.stopChan:
		e.logger.Info("Consuming stopped", "reason", "manual stop requested")
	}
	return nil
}

// startConsumer declares a queue for the routing key and spawns a consuming goroutine.
func (e *Engine) startConsumer(ctx context.Context, routingKey string) error {
	queueName := routingKey
	if _, err := e.channel.QueueDeclare(queueName, true, false, false, false, nil); err != nil {
		return fmt.Errorf("failed to declare queue %q: %w", queueName, err)
	}
	if e.cfg.Exchange != "" {
		if err := e.channel.QueueBind(queueName, routingKey, e.cfg.Exchange, false, nil); err != nil {
			return fmt.Errorf("failed to bind queue %q: %w", queueName, err)
		}
	}

	deliveries, err := e.channel.Consume(queueName, "", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("failed to consume queue %q: %w", queueName, err)
	}

	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		for {
			select {
			case delivery, ok := <-deliveries:
				if !ok {
					return
				}
				e.process(ctx, routingKey, delivery)
			case <-e.stopChan:
				return
			}
		}
	}()

	return nil
}

// process handles a single RabbitMQ delivery, dispatching it to the registered handler.
func (e *Engine) process(ctx context.Context, routingKey string, delivery amqp.Delivery) {
	e.mu.RLock()
	handler, ok := e.handlers[routingKey]
	e.mu.RUnlock()
	if !ok {
		e.logger.Debug("No handler registered for routing key, skipping delivery", "routing_key", routingKey)
		_ = delivery.Nack(false, true)
		return
	}

	spanCtx, span := e.tracer.Start(ctx, fmt.Sprintf("rabbitmq.receive.%s", routingKey),
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(
			attribute.String("messaging.system", "rabbitmq"),
			attribute.String("messaging.operation", "receive"),
			attribute.String("messaging.destination_kind", "queue"),
			attribute.String("messaging.destination_name", routingKey),
		),
	)
	defer span.End()

	if err := handler(spanCtx, delivery); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		e.logger.Error("RabbitMQ delivery handler failed", "routing_key", routingKey, "error", err)
		_ = delivery.Nack(false, true)
		return
	}
	_ = delivery.Ack(false)
}

// Stop gracefully shuts down the channel, connection, and in-flight handlers.
func (e *Engine) Stop() {
	e.logger.Info("Initiating RabbitMQ consumer engine shutdown...")

	select {
	case <-e.stopChan:
	default:
		close(e.stopChan)
	}

	if e.channel != nil {
		_ = e.channel.Close()
	}
	if e.conn != nil {
		_ = e.conn.Close()
	}

	e.wg.Wait()
	e.logger.Info("RabbitMQ consumer engine stopped gracefully.")
}
