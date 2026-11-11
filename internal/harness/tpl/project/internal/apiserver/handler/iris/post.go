package handler

import (
	"github.com/kataras/iris/v12"
	"github.com/onexstack/onexstack/pkg/errorsx"
	{{- if .Web.WithOTel}}
	"go.opentelemetry.io/otel"

	"{{.M.ModuleName}}/internal/{{.Web.Name}}/pkg/metrics"
	{{- end}}

	{{.Web.APIImportPath}}
)

// Create{{.Web.R.SingularName}} handles the HTTP request to create a new {{.Web.R.SingularLower}}.
func (h *Handler) Create{{.Web.R.SingularName}}(ctx iris.Context) {
	{{- if .Web.WithOTel}}
	c, span := otel.Tracer("handler").Start(ctx.Request().Context(), "Handler.Create{{.Web.R.SingularName}}")
	defer span.End()

	ctx.ResetRequest(ctx.Request().WithContext(c))

	metrics.M.RecordResourceCreate(c, "{{.Web.R.SingularLower}}")
	{{- end}}

	var rq {{.M.APIAlias}}.Create{{.Web.R.SingularName}}Request
	if err := ctx.ReadJSON(&rq); err != nil {
		writeResponse(ctx, nil, errorsx.ErrBind.WithMessage(err.Error()))
		return
	}
	if err := h.val.ValidateCreate{{.Web.R.SingularName}}Request(ctx.Request().Context(), &rq); err != nil {
		writeResponse(ctx, nil, err)
		return
	}

	resp, err := h.biz.{{.Web.R.BusinessFactoryName}}().Create(ctx.Request().Context(), &rq)
	writeResponse(ctx, resp, err)
}

// Update{{.Web.R.SingularName}} handles the HTTP request to update an existing {{.Web.R.SingularLower}}'s details.
func (h *Handler) Update{{.Web.R.SingularName}}(ctx iris.Context) {
	var rq {{.M.APIAlias}}.Update{{.Web.R.SingularName}}Request
	rq.{{.Web.R.SingularName}}ID = ctx.Params().GetString("{{.Web.R.SingularLowerFirst}}ID")
	if err := ctx.ReadJSON(&rq); err != nil {
		writeResponse(ctx, nil, errorsx.ErrBind.WithMessage(err.Error()))
		return
	}
	if err := h.val.ValidateUpdate{{.Web.R.SingularName}}Request(ctx.Request().Context(), &rq); err != nil {
		writeResponse(ctx, nil, err)
		return
	}

	resp, err := h.biz.{{.Web.R.BusinessFactoryName}}().Update(ctx.Request().Context(), &rq)
	writeResponse(ctx, resp, err)
}

// Delete{{.Web.R.SingularName}} handles the HTTP request to delete a single {{.Web.R.SingularLower}} specified by URI parameters.
func (h *Handler) Delete{{.Web.R.SingularName}}(ctx iris.Context) {
	var rq {{.M.APIAlias}}.Delete{{.Web.R.SingularName}}Request
	rq.{{.Web.R.SingularName}}ID = ctx.Params().GetString("{{.Web.R.SingularLowerFirst}}ID")
	if err := h.val.ValidateDelete{{.Web.R.SingularName}}Request(ctx.Request().Context(), &rq); err != nil {
		writeResponse(ctx, nil, err)
		return
	}

	resp, err := h.biz.{{.Web.R.BusinessFactoryName}}().Delete(ctx.Request().Context(), &rq)
	writeResponse(ctx, resp, err)
}

// Delete{{.Web.R.CollectionName}} handles the HTTP request to delete a collection of {{.Web.R.PluralLower}} specified in the body.
func (h *Handler) Delete{{.Web.R.CollectionName}}(ctx iris.Context) {
	var rq {{.M.APIAlias}}.Delete{{.Web.R.CollectionName}}Request
	if err := ctx.ReadJSON(&rq); err != nil {
		writeResponse(ctx, nil, errorsx.ErrBind.WithMessage(err.Error()))
		return
	}
	if err := h.val.ValidateDelete{{.Web.R.CollectionName}}Request(ctx.Request().Context(), &rq); err != nil {
		writeResponse(ctx, nil, err)
		return
	}

	resp, err := h.biz.{{.Web.R.BusinessFactoryName}}().DeleteCollection(ctx.Request().Context(), &rq)
	writeResponse(ctx, resp, err)
}

// Get{{.Web.R.SingularName}} retrieves details of a specific {{.Web.R.SingularLower}} based on the request parameters.
func (h *Handler) Get{{.Web.R.SingularName}}(ctx iris.Context) {
	{{- if .Web.WithOTel}}
	c, span := otel.Tracer("handler").Start(ctx.Request().Context(), "Handler.Get{{.Web.R.SingularName}}")
	defer span.End()

	ctx.ResetRequest(ctx.Request().WithContext(c))

	metrics.M.RecordResourceGet(c, "{{.Web.R.SingularLower}}")
	{{- end}}

	var rq {{.M.APIAlias}}.Get{{.Web.R.SingularName}}Request
	rq.{{.Web.R.SingularName}}ID = ctx.Params().GetString("{{.Web.R.SingularLowerFirst}}ID")
	if err := h.val.ValidateGet{{.Web.R.SingularName}}Request(ctx.Request().Context(), &rq); err != nil {
		writeResponse(ctx, nil, err)
		return
	}

	resp, err := h.biz.{{.Web.R.BusinessFactoryName}}().Get(ctx.Request().Context(), &rq)
	writeResponse(ctx, resp, err)
}

// List{{.Web.R.SingularName}} retrieves a list of {{.Web.R.PluralLower}} based on query parameters.
func (h *Handler) List{{.Web.R.SingularName}}(ctx iris.Context) {
	var rq {{.M.APIAlias}}.List{{.Web.R.SingularName}}Request
	if err := ctx.ReadQuery(&rq); err != nil {
		writeResponse(ctx, nil, errorsx.ErrBind.WithMessage(err.Error()))
		return
	}
	if err := h.val.ValidateList{{.Web.R.SingularName}}Request(ctx.Request().Context(), &rq); err != nil {
		writeResponse(ctx, nil, err)
		return
	}

	resp, err := h.biz.{{.Web.R.BusinessFactoryName}}().List(ctx.Request().Context(), &rq)
	writeResponse(ctx, resp, err)
}

func init() {
	Register(func(party iris.Party, handler *Handler, mws ...iris.Handler) {
		{{- if ne .Web.R.ResourcePathPrefix "" }}
		rg := party.Party("/{{.Web.R.ResourcePathPrefix}}/{{.Web.R.PluralLower}}")
		{{- else}}
		rg := party.Party("/{{.Web.R.PluralLower}}")
		{{- end}}
		rg.Use(mws...)
		rg.Post("/", handler.Create{{.Web.R.SingularName}})
		rg.Put("/{ {{.Web.R.SingularLowerFirst}}ID}", handler.Update{{.Web.R.SingularName}})
		rg.Delete("/{ {{.Web.R.SingularLowerFirst}}ID}", handler.Delete{{.Web.R.SingularName}})
		rg.Delete("/", handler.Delete{{.Web.R.CollectionName}})
		rg.Get("/{ {{.Web.R.SingularLowerFirst}}ID}", handler.Get{{.Web.R.SingularName}})
		rg.Get("/", handler.List{{.Web.R.SingularName}})
	})
}
