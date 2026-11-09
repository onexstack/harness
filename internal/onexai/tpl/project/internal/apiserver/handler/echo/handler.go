package handler

import (
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v4"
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
type Registrar func(group *echo.Group, h *Handler, mws ...echo.MiddlewareFunc)

var registrars []Registrar

// NewHandler creates a new instance of Handler.
func NewHandler(biz biz.IBiz, val *validation.Validator) *Handler {
	return &Handler{biz: biz, val: val}
}

// Register adds a new REST route registrar to the global registry.
func Register(r Registrar) {
	registrars = append(registrars, r)
}

// ApplyTo applies the registered REST API registrars to the provided Echo group.
func (h *Handler) ApplyTo(group *echo.Group, mws ...echo.MiddlewareFunc) {
	for _, r := range registrars {
		r(group, h, mws...)
	}

	slog.Info("rest api routes installed", "count", len(registrars))
}

// writeResponse writes a standardized JSON response, mirroring the gin core response format.
func writeResponse(c echo.Context, data any, err error) error {
	if err != nil {
		errx := errorsx.FromError(err)
		return c.JSON(errx.Code, core.ErrorResponse{
			Reason:   errx.Reason,
			Message:  errx.Message,
			Metadata: errx.Metadata,
		})
	}

	return c.JSON(http.StatusOK, data)
}
