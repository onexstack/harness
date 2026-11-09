{{- $D := or .Web .MQ .Job -}}
package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/onexstack/onexstack/pkg/core"
	{{- if $D.WithOTel}}
    "go.opentelemetry.io/otel"

    "{{.M.ModuleName}}/internal/{{$D.Name}}/pkg/metrics"
    {{- end}}
)

// Create{{$D.R.SingularName}} handles the HTTP request to create a new {{$D.R.SingularLower}}.
func (h *Handler) Create{{$D.R.SingularName}}(c *gin.Context) {
	{{- if $D.WithOTel}}
    ctx, span := otel.Tracer("handler").Start(c.Request.Context(), "Handler.Create{{$D.R.SingularName}}")
    defer span.End()

	// Update the Gin request context so subsequent middleware/handlers use the traced context.
	c.Request = c.Request.WithContext(ctx)

	metrics.M.RecordResourceCreate(ctx, "{{$D.R.SingularLower}}")
    {{- end}}

	core.HandleJSONRequest(c, h.biz.{{$D.R.BusinessFactoryName}}().Create, h.val.ValidateCreate{{$D.R.SingularName}}Request)
}

// Update{{$D.R.SingularName}} handles the HTTP request to update an existing {{$D.R.SingularLower}}'s details.
func (h *Handler) Update{{$D.R.SingularName}}(c *gin.Context) {
	core.HandleAllRequest(c, h.biz.{{$D.R.BusinessFactoryName}}().Update, h.val.ValidateUpdate{{$D.R.SingularName}}Request)
}

// Delete{{$D.R.SingularName}} handles the HTTP request to delete a single {{$D.R.SingularLower}} specified by URI parameters.
func (h *Handler) Delete{{$D.R.SingularName}}(c *gin.Context) {
	core.HandleUriRequest(c, h.biz.{{$D.R.BusinessFactoryName}}().Delete, h.val.ValidateDelete{{$D.R.SingularName}}Request)
}

// Delete{{$D.R.CollectionName}} handles the HTTP request to delete a collection of {{$D.R.PluralLower}} specified in the body.
func (h *Handler) Delete{{$D.R.CollectionName}}(c *gin.Context) {
    core.HandleJSONRequest(c, h.biz.{{$D.R.BusinessFactoryName}}().DeleteCollection, h.val.ValidateDelete{{$D.R.CollectionName}}Request)
}

// Get{{$D.R.SingularName}} retrieves details of a specific {{$D.R.SingularLower}} based on the request parameters.
func (h *Handler) Get{{$D.R.SingularName}}(c *gin.Context) {
	{{- if $D.WithOTel}}
    ctx, span := otel.Tracer("handler").Start( c.Request.Context(), "Handler.Get{{$D.R.SingularName}}")
    defer span.End()

	c.Request = c.Request.WithContext(ctx)

	metrics.M.RecordResourceGet(ctx, "{{$D.R.SingularLower}}")
    {{- end}}

	core.HandleUriRequest(c, h.biz.{{$D.R.BusinessFactoryName}}().Get, h.val.ValidateGet{{$D.R.SingularName}}Request)
}

// List{{$D.R.SingularName}} retrieves a list of {{$D.R.PluralLower}} based on query parameters.
func (h *Handler) List{{$D.R.SingularName}}(c *gin.Context) {
	core.HandleQueryRequest(c, h.biz.{{$D.R.BusinessFactoryName}}().List, h.val.ValidateList{{$D.R.SingularName}}Request)
}

{{- range $op := $D.R.Spec.ExpansionOperations }}
// {{ $op.Name }} handles the {{ $op.Method }} {{ $op.Path }} request (non-CRUD).
func (h *Handler) {{ $op.Name }}(c *gin.Context) {
	core.{{ $op.BindFunc }}(c, h.biz.{{ $D.R.BusinessFactoryName }}().{{ $op.Name }})
}
{{- end }}

func init() {
	Register(func(engine *gin.RouterGroup, handler *Handler, mws ...gin.HandlerFunc) {
		{{- if ne $D.R.ResourcePathPrefix "" }}
		rg := engine.Group("/{{$D.R.ResourcePathPrefix}}/{{$D.R.PluralLower}}", mws...)
		{{- else}}
		rg := engine.Group("/{{$D.R.PluralLower}}", mws...)
		{{- end}}
		rg.POST("", handler.Create{{$D.R.SingularName}})
		rg.PUT(":{{$D.R.SingularLowerFirst}}ID", handler.Update{{$D.R.SingularName}})
		rg.DELETE(":{{$D.R.SingularLowerFirst}}ID", handler.Delete{{$D.R.SingularName}})
		rg.DELETE("", handler.Delete{{$D.R.CollectionName}})
		rg.GET(":{{$D.R.SingularLowerFirst}}ID", handler.Get{{$D.R.SingularName}})
		rg.GET("", handler.List{{$D.R.SingularName}})
		{{- range $op := $D.R.Spec.ExpansionOperations }}
		rg.{{ $op.Method }}("{{ $op.RoutePath }}", handler.{{ $op.Name }})
		{{- end }}
	})
}
