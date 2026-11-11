package handler

import (
	"log/slog"

	"github.com/kataras/iris/v12"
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
type Registrar func(party iris.Party, h *Handler, mws ...iris.Handler)

var registrars []Registrar

// NewHandler creates a new instance of Handler.
func NewHandler(biz biz.IBiz, val *validation.Validator) *Handler {
	return &Handler{biz: biz, val: val}
}

// Register adds a new REST route registrar to the global registry.
func Register(r Registrar) {
	registrars = append(registrars, r)
}

// ApplyTo applies the registered REST API registrars to the provided Iris party.
func (h *Handler) ApplyTo(party iris.Party, mws ...iris.Handler) {
	for _, r := range registrars {
		r(party, h, mws...)
	}

	slog.Info("rest api routes installed", "count", len(registrars))
}

// writeResponse writes a standardized JSON response, mirroring the gin core response format.
func writeResponse(ctx iris.Context, data any, err error) {
	if err != nil {
		errx := errorsx.FromError(err)
		ctx.StopWithJSON(errx.Code, core.ErrorResponse{
			Reason:   errx.Reason,
			Message:  errx.Message,
			Metadata: errx.Metadata,
		})
		return
	}

	ctx.JSON(data)
}
