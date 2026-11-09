package handler

import (
	"github.com/labstack/echo/v4"
	"github.com/onexstack/onexstack/pkg/errorsx"
	{{- if .Web.WithOTel}}
	"go.opentelemetry.io/otel"

	"{{.M.ModuleName}}/internal/{{.Web.Name}}/pkg/metrics"
	{{- end}}

	{{.Web.APIImportPath}}
)

// Create{{.Web.R.SingularName}} handles the HTTP request to create a new {{.Web.R.SingularLower}}.
func (h *Handler) Create{{.Web.R.SingularName}}(c echo.Context) error {
	{{- if .Web.WithOTel}}
	ctx, span := otel.Tracer("handler").Start(c.Request().Context(), "Handler.Create{{.Web.R.SingularName}}")
	defer span.End()

	// Update the Echo request context so subsequent middleware/handlers use the traced context.
	c.SetRequest(c.Request().WithContext(ctx))

	metrics.M.RecordResourceCreate(ctx, "{{.Web.R.SingularLower}}")
	{{- end}}

	var rq {{.M.APIAlias}}.Create{{.Web.R.SingularName}}Request
	if err := c.Bind(&rq); err != nil {
		return writeResponse(c, nil, errorsx.ErrBind.WithMessage(err.Error()))
	}
	if err := h.val.ValidateCreate{{.Web.R.SingularName}}Request(c.Request().Context(), &rq); err != nil {
		return writeResponse(c, nil, err)
	}

	resp, err := h.biz.{{.Web.R.BusinessFactoryName}}().Create(c.Request().Context(), &rq)
	return writeResponse(c, resp, err)
}

// Update{{.Web.R.SingularName}} handles the HTTP request to update an existing {{.Web.R.SingularLower}}'s details.
func (h *Handler) Update{{.Web.R.SingularName}}(c echo.Context) error {
	var rq {{.M.APIAlias}}.Update{{.Web.R.SingularName}}Request
	if err := c.Bind(&rq); err != nil {
		return writeResponse(c, nil, errorsx.ErrBind.WithMessage(err.Error()))
	}
	if err := h.val.ValidateUpdate{{.Web.R.SingularName}}Request(c.Request().Context(), &rq); err != nil {
		return writeResponse(c, nil, err)
	}

	resp, err := h.biz.{{.Web.R.BusinessFactoryName}}().Update(c.Request().Context(), &rq)
	return writeResponse(c, resp, err)
}

// Delete{{.Web.R.SingularName}} handles the HTTP request to delete a single {{.Web.R.SingularLower}} specified by URI parameters.
func (h *Handler) Delete{{.Web.R.SingularName}}(c echo.Context) error {
	var rq {{.M.APIAlias}}.Delete{{.Web.R.SingularName}}Request
	if err := c.Bind(&rq); err != nil {
		return writeResponse(c, nil, errorsx.ErrBind.WithMessage(err.Error()))
	}
	if err := h.val.ValidateDelete{{.Web.R.SingularName}}Request(c.Request().Context(), &rq); err != nil {
		return writeResponse(c, nil, err)
	}

	resp, err := h.biz.{{.Web.R.BusinessFactoryName}}().Delete(c.Request().Context(), &rq)
	return writeResponse(c, resp, err)
}

// Delete{{.Web.R.CollectionName}} handles the HTTP request to delete a collection of {{.Web.R.PluralLower}} specified in the body.
func (h *Handler) Delete{{.Web.R.CollectionName}}(c echo.Context) error {
	var rq {{.M.APIAlias}}.Delete{{.Web.R.CollectionName}}Request
	if err := c.Bind(&rq); err != nil {
		return writeResponse(c, nil, errorsx.ErrBind.WithMessage(err.Error()))
	}
	if err := h.val.ValidateDelete{{.Web.R.CollectionName}}Request(c.Request().Context(), &rq); err != nil {
		return writeResponse(c, nil, err)
	}

	resp, err := h.biz.{{.Web.R.BusinessFactoryName}}().DeleteCollection(c.Request().Context(), &rq)
	return writeResponse(c, resp, err)
}

// Get{{.Web.R.SingularName}} retrieves details of a specific {{.Web.R.SingularLower}} based on the request parameters.
func (h *Handler) Get{{.Web.R.SingularName}}(c echo.Context) error {
	{{- if .Web.WithOTel}}
	ctx, span := otel.Tracer("handler").Start(c.Request().Context(), "Handler.Get{{.Web.R.SingularName}}")
	defer span.End()

	c.SetRequest(c.Request().WithContext(ctx))

	metrics.M.RecordResourceGet(ctx, "{{.Web.R.SingularLower}}")
	{{- end}}

	var rq {{.M.APIAlias}}.Get{{.Web.R.SingularName}}Request
	if err := c.Bind(&rq); err != nil {
		return writeResponse(c, nil, errorsx.ErrBind.WithMessage(err.Error()))
	}
	if err := h.val.ValidateGet{{.Web.R.SingularName}}Request(c.Request().Context(), &rq); err != nil {
		return writeResponse(c, nil, err)
	}

	resp, err := h.biz.{{.Web.R.BusinessFactoryName}}().Get(c.Request().Context(), &rq)
	return writeResponse(c, resp, err)
}

// List{{.Web.R.SingularName}} retrieves a list of {{.Web.R.PluralLower}} based on query parameters.
func (h *Handler) List{{.Web.R.SingularName}}(c echo.Context) error {
	var rq {{.M.APIAlias}}.List{{.Web.R.SingularName}}Request
	if err := c.Bind(&rq); err != nil {
		return writeResponse(c, nil, errorsx.ErrBind.WithMessage(err.Error()))
	}
	if err := h.val.ValidateList{{.Web.R.SingularName}}Request(c.Request().Context(), &rq); err != nil {
		return writeResponse(c, nil, err)
	}

	resp, err := h.biz.{{.Web.R.BusinessFactoryName}}().List(c.Request().Context(), &rq)
	return writeResponse(c, resp, err)
}

func init() {
	Register(func(group *echo.Group, handler *Handler, mws ...echo.MiddlewareFunc) {
		{{- if ne .Web.R.ResourcePathPrefix "" }}
		rg := group.Group("/{{.Web.R.ResourcePathPrefix}}/{{.Web.R.PluralLower}}", mws...)
		{{- else}}
		rg := group.Group("/{{.Web.R.PluralLower}}", mws...)
		{{- end}}
		rg.POST("", handler.Create{{.Web.R.SingularName}})
		rg.PUT("/:{{.Web.R.SingularLowerFirst}}ID", handler.Update{{.Web.R.SingularName}})
		rg.DELETE("/:{{.Web.R.SingularLowerFirst}}ID", handler.Delete{{.Web.R.SingularName}})
		rg.DELETE("", handler.Delete{{.Web.R.CollectionName}})
		rg.GET("/:{{.Web.R.SingularLowerFirst}}ID", handler.Get{{.Web.R.SingularName}})
		rg.GET("", handler.List{{.Web.R.SingularName}})
	})
}
