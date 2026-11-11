package handler

import (
	"log/slog"

	"{{.M.ModuleName}}/internal/pkg/rabbitmq"
	"{{.M.ModuleName}}/internal/{{.MQ.Name}}/biz"
	"{{.M.ModuleName}}/internal/{{.MQ.Name}}/pkg/validation"
)

// Handler manages the business logic for API requests and event processing.
type Handler struct {
	biz biz.IBiz
	val *validation.Validator
}

// Registrar defines a function signature for subscribing to RabbitMQ routing keys.
type Registrar func(engine *rabbitmq.Engine, h *Handler)

var registrars []Registrar

// NewHandler creates a new instance of Handler.
func NewHandler(biz biz.IBiz, val *validation.Validator) *Handler {
	return &Handler{
		biz: biz,
		val: val,
	}
}

// Register adds a new routing key subscriber to the global registry.
func Register(r Registrar) {
	registrars = append(registrars, r)
}

// ApplyTo applies the registered routing key subscribers to the provided rabbitmq engine.
func (h *Handler) ApplyTo(engine *rabbitmq.Engine) {
	for _, r := range registrars {
		r(engine, h)
	}

	slog.Info("rabbitmq routing key subscribers installed", "count", len(registrars))
}
