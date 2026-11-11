package nsq

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/nsqio/go-nsq"
	"github.com/onexstack/onexstack/pkg/logger"
	sloglogger "github.com/onexstack/onexstack/pkg/logger/slog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// HandlerFunc defines the function signature for processing messages of a specific topic.
type HandlerFunc func(ctx context.Context, msg *nsq.Message) error

// Config holds the connection parameters used to build NSQ consumers.
type Config struct {
	NSQDAddr    string
	LookupdAddr string
	Channel     string
	MaxInFlight int
	DialTimeout time.Duration
}

// Engine is a generic NSQ consumer engine that subscribes one consumer per
// registered topic and dispatches messages to the matching handler.
type Engine struct {
	cfg       Config
	tracer    trace.Tracer
	handlers  map[string]HandlerFunc
	mu        sync.RWMutex
	logger    logger.Logger
	wg        sync.WaitGroup
	consumers []*nsq.Consumer
	stopChan  chan struct{}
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

// NewEngine initializes the engine with the given connection configuration.
func NewEngine(cfg Config, opts ...Option) (*Engine, error) {
	e := &Engine{
		cfg:      cfg,
		handlers: make(map[string]HandlerFunc),
		logger:   sloglogger.Default(),
		tracer:   otel.Tracer("nsq-consumer-engine"),
		stopChan: make(chan struct{}),
	}
	for _, opt := range opts {
		opt(e)
	}
	return e, nil
}

// Register dynamically registers a topic and its handler function with the engine.
func (e *Engine) Register(topic string, handler HandlerFunc) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if _, exists := e.handlers[topic]; exists {
		e.logger.Warn("Overwriting handler for topic", "topic", topic)
	}
	e.handlers[topic] = handler
	e.logger.Info("Registered handler for topic", "topic", topic)
}

// Start creates one consumer per registered topic and blocks until ctx is
// canceled or Stop is called.
func (e *Engine) Start(ctx context.Context) error {
	e.mu.RLock()
	topics := make([]string, 0, len(e.handlers))
	for topic := range e.handlers {
		topics = append(topics, topic)
	}
	e.mu.RUnlock()

	for _, topic := range topics {
		consumer, err := e.newConsumer(topic)
		if err != nil {
			return err
		}
		e.consumers = append(e.consumers, consumer)
	}

	e.logger.Info("NSQ consumer engine started", "topics", len(topics))

	select {
	case <-ctx.Done():
		e.logger.Info("Polling stopped", "reason", "context canceled")
	case <-e.stopChan:
		e.logger.Info("Polling stopped", "reason", "manual stop requested")
	}
	return nil
}

// newConsumer builds and connects a single NSQ consumer for the given topic.
func (e *Engine) newConsumer(topic string) (*nsq.Consumer, error) {
	config := nsq.NewConfig()
	config.DialTimeout = e.cfg.DialTimeout
	config.MaxInFlight = e.cfg.MaxInFlight

	consumer, err := nsq.NewConsumer(topic, e.cfg.Channel, config)
	if err != nil {
		return nil, fmt.Errorf("failed to create NSQ consumer for topic %q: %w", topic, err)
	}
	consumer.AddHandler(nsq.HandlerFunc(e.makeHandler(topic)))

	if e.cfg.LookupdAddr != "" {
		if err := consumer.ConnectToNSQLookupd(e.cfg.LookupdAddr); err != nil {
			return nil, err
		}
	} else if err := consumer.ConnectToNSQD(e.cfg.NSQDAddr); err != nil {
		return nil, err
	}
	return consumer, nil
}

// makeHandler adapts a topic-specific HandlerFunc to the nsq.Handler interface,
// adding OpenTelemetry tracing and error logging.
func (e *Engine) makeHandler(topic string) func(msg *nsq.Message) error {
	return func(msg *nsq.Message) error {
		e.wg.Add(1)
		defer e.wg.Done()

		e.mu.RLock()
		handler, ok := e.handlers[topic]
		e.mu.RUnlock()
		if !ok {
			e.logger.Debug("No handler registered for topic, skipping message", "topic", topic)
			return nil
		}

		ctx := context.Background()
		spanCtx, span := e.tracer.Start(ctx, fmt.Sprintf("nsq.receive.%s", topic),
			trace.WithSpanKind(trace.SpanKindConsumer),
			trace.WithAttributes(
				attribute.String("messaging.system", "nsq"),
				attribute.String("messaging.operation", "receive"),
				attribute.String("messaging.destination_kind", "topic"),
				attribute.String("messaging.destination_name", topic),
			),
		)
		defer span.End()

		if err := handler(spanCtx, msg); err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			e.logger.Error("NSQ message handler failed", "topic", topic, "error", err)
			return err
		}
		return nil
	}
}

// Stop gracefully shuts down all consumers and waits for in-flight handlers.
func (e *Engine) Stop() {
	e.logger.Info("Initiating NSQ consumer engine shutdown...")

	select {
	case <-e.stopChan:
	default:
		close(e.stopChan)
	}

	for _, consumer := range e.consumers {
		consumer.Stop()
	}

	e.wg.Wait()
	e.logger.Info("NSQ consumer engine stopped gracefully.")
}
