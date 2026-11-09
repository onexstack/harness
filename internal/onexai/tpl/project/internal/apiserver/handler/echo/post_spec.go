{{- $D := or .Web .MQ .Job -}}
package handler

import (
	"github.com/labstack/echo/v4"
	"github.com/onexstack/onexstack/pkg/errorsx"
	{{- if $D.WithOTel}}
	"go.opentelemetry.io/otel"

	"{{.M.ModuleName}}/internal/{{$D.Name}}/pkg/metrics"
	{{- end}}

	{{$D.APIImportPath}}
)

// Create{{$D.R.SingularName}} handles the HTTP request to create a new {{$D.R.SingularLower}}.
func (h *Handler) Create{{$D.R.SingularName}}(c echo.Context) error {
	{{- if $D.WithOTel}}
	ctx, span := otel.Tracer("handler").Start(c.Request().Context(), "Handler.Create{{$D.R.SingularName}}")
	defer span.End()

	// Update the Echo request context so subsequent middleware/handlers use the traced context.
	c.SetRequest(c.Request().WithContext(ctx))

	metrics.M.RecordResourceCreate(ctx, "{{$D.R.SingularLower}}")
	{{- end}}

	var rq {{.M.APIAlias}}.Create{{$D.R.SingularName}}Request
	if err := c.Bind(&rq); err != nil {
		return writeResponse(c, nil, errorsx.ErrBind.WithMessage(err.Error()))
	}
	if err := h.val.ValidateCreate{{$D.R.SingularName}}Request(c.Request().Context(), &rq); err != nil {
		return writeResponse(c, nil, err)
	}

	resp, err := h.biz.{{$D.R.BusinessFactoryName}}().Create(c.Request().Context(), &rq)
	return writeResponse(c, resp, err)
}

// Update{{$D.R.SingularName}} handles the HTTP request to update an existing {{$D.R.SingularLower}}'s details.
func (h *Handler) Update{{$D.R.SingularName}}(c echo.Context) error {
	var rq {{.M.APIAlias}}.Update{{$D.R.SingularName}}Request
	if err := c.Bind(&rq); err != nil {
		return writeResponse(c, nil, errorsx.ErrBind.WithMessage(err.Error()))
	}
	if err := h.val.ValidateUpdate{{$D.R.SingularName}}Request(c.Request().Context(), &rq); err != nil {
		return writeResponse(c, nil, err)
	}

	resp, err := h.biz.{{$D.R.BusinessFactoryName}}().Update(c.Request().Context(), &rq)
	return writeResponse(c, resp, err)
}

// Delete{{$D.R.SingularName}} handles the HTTP request to delete a single {{$D.R.SingularLower}} specified by URI parameters.
func (h *Handler) Delete{{$D.R.SingularName}}(c echo.Context) error {
	var rq {{.M.APIAlias}}.Delete{{$D.R.SingularName}}Request
	if err := c.Bind(&rq); err != nil {
		return writeResponse(c, nil, errorsx.ErrBind.WithMessage(err.Error()))
	}
	if err := h.val.ValidateDelete{{$D.R.SingularName}}Request(c.Request().Context(), &rq); err != nil {
		return writeResponse(c, nil, err)
	}

	resp, err := h.biz.{{$D.R.BusinessFactoryName}}().Delete(c.Request().Context(), &rq)
	return writeResponse(c, resp, err)
}

// Delete{{$D.R.CollectionName}} handles the HTTP request to delete a collection of {{$D.R.PluralLower}} specified in the body.
func (h *Handler) Delete{{$D.R.CollectionName}}(c echo.Context) error {
	var rq {{.M.APIAlias}}.Delete{{$D.R.CollectionName}}Request
	if err := c.Bind(&rq); err != nil {
		return writeResponse(c, nil, errorsx.ErrBind.WithMessage(err.Error()))
	}
	if err := h.val.ValidateDelete{{$D.R.CollectionName}}Request(c.Request().Context(), &rq); err != nil {
		return writeResponse(c, nil, err)
	}

	resp, err := h.biz.{{$D.R.BusinessFactoryName}}().DeleteCollection(c.Request().Context(), &rq)
	return writeResponse(c, resp, err)
}

// Get{{$D.R.SingularName}} retrieves details of a specific {{$D.R.SingularLower}} based on the request parameters.
func (h *Handler) Get{{$D.R.SingularName}}(c echo.Context) error {
	{{- if $D.WithOTel}}
	ctx, span := otel.Tracer("handler").Start(c.Request().Context(), "Handler.Get{{$D.R.SingularName}}")
	defer span.End()

	c.SetRequest(c.Request().WithContext(ctx))

	metrics.M.RecordResourceGet(ctx, "{{$D.R.SingularLower}}")
	{{- end}}

	var rq {{.M.APIAlias}}.Get{{$D.R.SingularName}}Request
	if err := c.Bind(&rq); err != nil {
		return writeResponse(c, nil, errorsx.ErrBind.WithMessage(err.Error()))
	}
	if err := h.val.ValidateGet{{$D.R.SingularName}}Request(c.Request().Context(), &rq); err != nil {
		return writeResponse(c, nil, err)
	}

	resp, err := h.biz.{{$D.R.BusinessFactoryName}}().Get(c.Request().Context(), &rq)
	return writeResponse(c, resp, err)
}

// List{{$D.R.SingularName}} retrieves a list of {{$D.R.PluralLower}} based on query parameters.
func (h *Handler) List{{$D.R.SingularName}}(c echo.Context) error {
	var rq {{.M.APIAlias}}.List{{$D.R.SingularName}}Request
	if err := c.Bind(&rq); err != nil {
		return writeResponse(c, nil, errorsx.ErrBind.WithMessage(err.Error()))
	}
	if err := h.val.ValidateList{{$D.R.SingularName}}Request(c.Request().Context(), &rq); err != nil {
		return writeResponse(c, nil, err)
	}

	resp, err := h.biz.{{$D.R.BusinessFactoryName}}().List(c.Request().Context(), &rq)
	return writeResponse(c, resp, err)
}

{{- range $op := $D.R.Spec.ExpansionOperations }}
// {{ $op.Name }} handles the {{ $op.Method }} {{ $op.Path }} request (non-CRUD).
func (h *Handler) {{ $op.Name }}(c echo.Context) error {
	var rq {{ $.M.APIAlias }}.{{ $op.Name }}Request
{{- range $p := $op.Params }}{{- if eq $p.In "path" }}
	rq.{{ $p.GoName }} = c.Param("{{ $p.Name }}")
{{- end }}{{- end }}
{{- if $op.HasBody }}
	if err := c.Bind(&rq); err != nil {
		return writeResponse(c, nil, errorsx.ErrBind.WithMessage(err.Error()))
	}
{{- end }}
	resp, err := h.biz.{{ $D.R.BusinessFactoryName }}().{{ $op.Name }}(c.Request().Context(), &rq)
	return writeResponse(c, resp, err)
}
{{- end }}

func init() {
	Register(func(group *echo.Group, handler *Handler, mws ...echo.MiddlewareFunc) {
		{{- if ne $D.R.ResourcePathPrefix "" }}
		rg := group.Group("/{{$D.R.ResourcePathPrefix}}/{{$D.R.PluralLower}}", mws...)
		{{- else}}
		rg := group.Group("/{{$D.R.PluralLower}}", mws...)
		{{- end}}
		rg.POST("", handler.Create{{$D.R.SingularName}})
		rg.PUT("/:{{$D.R.SingularLowerFirst}}ID", handler.Update{{$D.R.SingularName}})
		rg.DELETE("/:{{$D.R.SingularLowerFirst}}ID", handler.Delete{{$D.R.SingularName}})
		rg.DELETE("", handler.Delete{{$D.R.CollectionName}})
		rg.GET("/:{{$D.R.SingularLowerFirst}}ID", handler.Get{{$D.R.SingularName}})
		rg.GET("", handler.List{{$D.R.SingularName}})
		{{- range $op := $D.R.Spec.ExpansionOperations }}
		rg.{{ $op.Method }}("/{{ $op.RoutePath }}", handler.{{ $op.Name }})
		{{- end }}
	})
}
