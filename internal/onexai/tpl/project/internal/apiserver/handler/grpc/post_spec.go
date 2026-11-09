{{- $D := or .Web .MQ .Job -}}
package handler

import (
	"context"

	{{$D.APIImportPath}}
    {{- if $D.WithOTel}}
    "go.opentelemetry.io/otel"

    "{{.M.ModuleName}}/internal/{{$D.Name}}/pkg/metrics"
    {{- end}}
)

// Create{{$D.R.SingularName}} handles the creation of a new {{$D.R.SingularLower}}.
func (h *Handler) Create{{$D.R.SingularName}}(ctx context.Context, rq *{{.M.APIAlias}}.Create{{$D.R.SingularName}}Request) (*{{.M.APIAlias}}.Create{{$D.R.SingularName}}Response, error) {
	{{- if $D.WithOTel}}
    ctx, span := otel.Tracer("handler").Start(ctx, "Handler.Create{{$D.R.SingularName}}")
    defer span.End()

    metrics.M.RecordResourceCreate(ctx, "{{$D.R.SingularLower}}")
    {{- end}}

	return h.biz.{{$D.R.BusinessFactoryName}}().Create(ctx, rq)
}

// Update{{$D.R.SingularName}} handles updating an existing {{$D.R.SingularLower}}'s details.
func (h *Handler) Update{{$D.R.SingularName}}(ctx context.Context, rq *{{.M.APIAlias}}.Update{{$D.R.SingularName}}Request) (*{{.M.APIAlias}}.Update{{$D.R.SingularName}}Response, error) {
	return h.biz.{{$D.R.BusinessFactoryName}}().Update(ctx, rq)
}

// Delete{{$D.R.SingularName}} handles the deletion of a single {{$D.R.SingularLower}}.
func (h *Handler) Delete{{$D.R.SingularName}}(ctx context.Context, rq *{{.M.APIAlias}}.Delete{{$D.R.SingularName}}Request) (*{{.M.APIAlias}}.Delete{{$D.R.SingularName}}Response, error) {
	return h.biz.{{$D.R.BusinessFactoryName}}().Delete(ctx, rq)
}

// Delete{{$D.R.CollectionName}} deletes one or more {{$D.R.PluralName}}.
func (h *Handler) Delete{{$D.R.CollectionName}}(ctx context.Context, rq *{{.M.APIAlias}}.Delete{{$D.R.CollectionName}}Request) (*{{.M.APIAlias}}.Delete{{$D.R.CollectionName}}Response, error) {
    return h.biz.{{$D.R.BusinessFactoryName}}().DeleteCollection(ctx, rq)
}

// Get{{$D.R.SingularName}} retrieves information about a specific {{$D.R.SingularLower}}.
func (h *Handler) Get{{$D.R.SingularName}}(ctx context.Context, rq *{{.M.APIAlias}}.Get{{$D.R.SingularName}}Request) (*{{.M.APIAlias}}.Get{{$D.R.SingularName}}Response, error) {
	{{- if $D.WithOTel}}
    ctx, span := otel.Tracer("handler").Start(ctx, "Handler.Get{{$D.R.SingularName}}")
    defer span.End()

    metrics.M.RecordResourceGet(ctx, "{{$D.R.SingularLower}}")
    {{- end}}

	return h.biz.{{$D.R.BusinessFactoryName}}().Get(ctx, rq)
}

// List{{$D.R.SingularName}} retrieves a list of {{$D.R.PluralLower}} based on query parameters.
func (h *Handler) List{{$D.R.SingularName}}(ctx context.Context, rq *{{.M.APIAlias}}.List{{$D.R.SingularName}}Request) (*{{.M.APIAlias}}.List{{$D.R.SingularName}}Response, error) {
	return h.biz.{{$D.R.BusinessFactoryName}}().List(ctx, rq)
}

{{- range $op := $D.R.Spec.ExpansionOperations }}
// {{ $op.Name }} handles the {{ $op.Method }} {{ $op.Path }} RPC (non-CRUD).
func (h *Handler) {{ $op.Name }}(ctx context.Context, rq *{{ $.M.APIAlias }}.{{ $op.Name }}Request) (*{{ $.M.APIAlias }}.{{ $op.Name }}Response, error) {
	return h.biz.{{ $D.R.BusinessFactoryName }}().{{ $op.Name }}(ctx, rq)
}
{{- end }}
