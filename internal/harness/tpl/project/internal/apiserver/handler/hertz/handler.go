package handler

import (
	"log/slog"
	"net/http"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/route"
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
type Registrar func(group *route.RouterGroup, h *Handler, mws ...app.HandlerFunc)

var registrars []Registrar

// NewHandler creates a new instance of Handler.
func NewHandler(biz biz.IBiz, val *validation.Validator) *Handler {
	return &Handler{biz: biz, val: val}
}

// Register adds a new REST route registrar to the global registry.
func Register(r Registrar) {
	registrars = append(registrars, r)
}

// ApplyTo applies the registered REST API registrars to the provided Hertz group.
func (h *Handler) ApplyTo(group *route.RouterGroup, mws ...app.HandlerFunc) {
	for _, r := range registrars {
		r(group, h, mws...)
	}

	slog.Info("rest api routes installed", "count", len(registrars))
}

// writeResponse writes a standardized JSON response, mirroring the gin core response format.
func writeResponse(ctx *app.RequestContext, data any, err error) {
	if err != nil {
		errx := errorsx.FromError(err)
		ctx.JSON(errx.Code, core.ErrorResponse{
			Reason:   errx.Reason,
			Message:  errx.Message,
			Metadata: errx.Metadata,
		})
		return
	}

	ctx.JSON(http.StatusOK, data)
}
