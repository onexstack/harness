{{- $D := or .Web .MQ .Job -}}
package handler

import (
	"github.com/kataras/iris/v12"
	"github.com/onexstack/onexstack/pkg/errorsx"
	{{- if $D.WithOTel}}
	"go.opentelemetry.io/otel"

	"{{.M.ModuleName}}/internal/{{$D.Name}}/pkg/metrics"
	{{- end}}

	{{$D.APIImportPath}}
)

// Create{{$D.R.SingularName}} handles the HTTP request to create a new {{$D.R.SingularLower}}.
func (h *Handler) Create{{$D.R.SingularName}}(ctx iris.Context) {
	{{- if $D.WithOTel}}
	c, span := otel.Tracer("handler").Start(ctx.Request().Context(), "Handler.Create{{$D.R.SingularName}}")
	defer span.End()

	ctx.ResetRequest(ctx.Request().WithContext(c))

	metrics.M.RecordResourceCreate(c, "{{$D.R.SingularLower}}")
	{{- end}}

	var rq {{.M.APIAlias}}.Create{{$D.R.SingularName}}Request
	if err := ctx.ReadJSON(&rq); err != nil {
		writeResponse(ctx, nil, errorsx.ErrBind.WithMessage(err.Error()))
		return
	}
	if err := h.val.ValidateCreate{{$D.R.SingularName}}Request(ctx.Request().Context(), &rq); err != nil {
		writeResponse(ctx, nil, err)
		return
	}

	resp, err := h.biz.{{$D.R.BusinessFactoryName}}().Create(ctx.Request().Context(), &rq)
	writeResponse(ctx, resp, err)
}

// Update{{$D.R.SingularName}} handles the HTTP request to update an existing {{$D.R.SingularLower}}'s details.
func (h *Handler) Update{{$D.R.SingularName}}(ctx iris.Context) {
	var rq {{.M.APIAlias}}.Update{{$D.R.SingularName}}Request
	rq.{{$D.R.SingularName}}ID = ctx.Params().GetString("{{$D.R.SingularLowerFirst}}ID")
	if err := ctx.ReadJSON(&rq); err != nil {
		writeResponse(ctx, nil, errorsx.ErrBind.WithMessage(err.Error()))
		return
	}
	if err := h.val.ValidateUpdate{{$D.R.SingularName}}Request(ctx.Request().Context(), &rq); err != nil {
		writeResponse(ctx, nil, err)
		return
	}

	resp, err := h.biz.{{$D.R.BusinessFactoryName}}().Update(ctx.Request().Context(), &rq)
	writeResponse(ctx, resp, err)
}

// Delete{{$D.R.SingularName}} handles the HTTP request to delete a single {{$D.R.SingularLower}} specified by URI parameters.
func (h *Handler) Delete{{$D.R.SingularName}}(ctx iris.Context) {
	var rq {{.M.APIAlias}}.Delete{{$D.R.SingularName}}Request
	rq.{{$D.R.SingularName}}ID = ctx.Params().GetString("{{$D.R.SingularLowerFirst}}ID")
	if err := h.val.ValidateDelete{{$D.R.SingularName}}Request(ctx.Request().Context(), &rq); err != nil {
		writeResponse(ctx, nil, err)
		return
	}

	resp, err := h.biz.{{$D.R.BusinessFactoryName}}().Delete(ctx.Request().Context(), &rq)
	writeResponse(ctx, resp, err)
}

// Delete{{$D.R.CollectionName}} handles the HTTP request to delete a collection of {{$D.R.PluralLower}} specified in the body.
func (h *Handler) Delete{{$D.R.CollectionName}}(ctx iris.Context) {
	var rq {{.M.APIAlias}}.Delete{{$D.R.CollectionName}}Request
	if err := ctx.ReadJSON(&rq); err != nil {
		writeResponse(ctx, nil, errorsx.ErrBind.WithMessage(err.Error()))
		return
	}
	if err := h.val.ValidateDelete{{$D.R.CollectionName}}Request(ctx.Request().Context(), &rq); err != nil {
		writeResponse(ctx, nil, err)
		return
	}

	resp, err := h.biz.{{$D.R.BusinessFactoryName}}().DeleteCollection(ctx.Request().Context(), &rq)
	writeResponse(ctx, resp, err)
}

// Get{{$D.R.SingularName}} retrieves details of a specific {{$D.R.SingularLower}} based on the request parameters.
func (h *Handler) Get{{$D.R.SingularName}}(ctx iris.Context) {
	{{- if $D.WithOTel}}
	c, span := otel.Tracer("handler").Start(ctx.Request().Context(), "Handler.Get{{$D.R.SingularName}}")
	defer span.End()

	ctx.ResetRequest(ctx.Request().WithContext(c))

	metrics.M.RecordResourceGet(c, "{{$D.R.SingularLower}}")
	{{- end}}

	var rq {{.M.APIAlias}}.Get{{$D.R.SingularName}}Request
	rq.{{$D.R.SingularName}}ID = ctx.Params().GetString("{{$D.R.SingularLowerFirst}}ID")
	if err := h.val.ValidateGet{{$D.R.SingularName}}Request(ctx.Request().Context(), &rq); err != nil {
		writeResponse(ctx, nil, err)
		return
	}

	resp, err := h.biz.{{$D.R.BusinessFactoryName}}().Get(ctx.Request().Context(), &rq)
	writeResponse(ctx, resp, err)
}

// List{{$D.R.SingularName}} retrieves a list of {{$D.R.PluralLower}} based on query parameters.
func (h *Handler) List{{$D.R.SingularName}}(ctx iris.Context) {
	var rq {{.M.APIAlias}}.List{{$D.R.SingularName}}Request
	if err := ctx.ReadQuery(&rq); err != nil {
		writeResponse(ctx, nil, errorsx.ErrBind.WithMessage(err.Error()))
		return
	}
	if err := h.val.ValidateList{{$D.R.SingularName}}Request(ctx.Request().Context(), &rq); err != nil {
		writeResponse(ctx, nil, err)
		return
	}

	resp, err := h.biz.{{$D.R.BusinessFactoryName}}().List(ctx.Request().Context(), &rq)
	writeResponse(ctx, resp, err)
}

{{- range $op := $D.R.Spec.ExpansionOperations }}
// {{ $op.Name }} handles the {{ $op.Method }} {{ $op.Path }} request (non-CRUD).
func (h *Handler) {{ $op.Name }}(ctx iris.Context) {
	var rq {{ $.M.APIAlias }}.{{ $op.Name }}Request
{{- range $p := $op.Params }}{{- if eq $p.In "path" }}
	rq.{{ $p.GoName }} = ctx.Params().GetString("{{ $p.Name }}")
{{- end }}{{- end }}
{{- if $op.HasBody }}
	if err := ctx.ReadJSON(&rq); err != nil {
		writeResponse(ctx, nil, errorsx.ErrBind.WithMessage(err.Error()))
		return
	}
{{- end }}
	resp, err := h.biz.{{ $D.R.BusinessFactoryName }}().{{ $op.Name }}(ctx.Request().Context(), &rq)
	writeResponse(ctx, resp, err)
}
{{- end }}

func init() {
	Register(func(party iris.Party, handler *Handler, mws ...iris.Handler) {
		{{- if ne $D.R.ResourcePathPrefix "" }}
		rg := party.Party("/{{$D.R.ResourcePathPrefix}}/{{$D.R.PluralLower}}")
		{{- else}}
		rg := party.Party("/{{$D.R.PluralLower}}")
		{{- end}}
		rg.Use(mws...)
		rg.Post("/", handler.Create{{$D.R.SingularName}})
		rg.Put("/{ {{$D.R.SingularLowerFirst}}ID}", handler.Update{{$D.R.SingularName}})
		rg.Delete("/{ {{$D.R.SingularLowerFirst}}ID}", handler.Delete{{$D.R.SingularName}})
		rg.Delete("/", handler.Delete{{$D.R.CollectionName}})
		rg.Get("/{ {{$D.R.SingularLowerFirst}}ID}", handler.Get{{$D.R.SingularName}})
		rg.Get("/", handler.List{{$D.R.SingularName}})
		{{- range $op := $D.R.Spec.ExpansionOperations }}
		rg.{{ $op.Method }}("/{{ $op.IrisRoutePath }}", handler.{{ $op.Name }})
		{{- end }}
	})
}
