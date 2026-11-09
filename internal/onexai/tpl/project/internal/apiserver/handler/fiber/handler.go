package handler

import (
	"log/slog"

	"github.com/gofiber/fiber/v2"
	"github.com/onexstack/onexstack/pkg/core"
	"github.com/onexstack/onexstack/pkg/errorsx"

	"{{.M.ModuleName}}/internal/{{.Web.Name}}/biz"
	"{{.M.ModuleName}}/internal/{{.Web.Name}}/pkg/validation"
)

// Handler manages the business logic for API requests and event processing.
type Handler struct {
	biz biz.IBiz
	val *validation.Validator
}

// Registrar defines a function signature for registering HTTP routes.
type Registrar func(group fiber.Router, h *Handler, mws ...fiber.Handler)

var registrars []Registrar

// NewHandler creates a new instance of Handler.
func NewHandler(biz biz.IBiz, val *validation.Validator) *Handler {
	return &Handler{biz: biz, val: val}
}

// Register adds a new REST route registrar to the global registry.
func Register(r Registrar) {
	registrars = append(registrars, r)
}

// ApplyTo applies the registered REST API registrars to the provided Fiber group.
func (h *Handler) ApplyTo(group fiber.Router, mws ...fiber.Handler) {
	for _, r := range registrars {
		r(group, h, mws...)
	}

	slog.Info("rest api routes installed", "count", len(registrars))
}

// writeResponse writes a standardized JSON response, mirroring the gin core response format.
func writeResponse(c *fiber.Ctx, data any, err error) error {
	if err != nil {
		errx := errorsx.FromError(err)
		return c.Status(errx.Code).JSON(core.ErrorResponse{
			Reason:   errx.Reason,
			Message:  errx.Message,
			Metadata: errx.Metadata,
		})
	}

	return c.JSON(data)
}
