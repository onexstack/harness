{{- $D := or .Web .MQ .Job -}}
package conversion

import (
	"google.golang.org/protobuf/types/known/timestamppb"
	{{- if $D.R.Spec.NeedsStruct }}
	"google.golang.org/protobuf/types/known/structpb"
	{{- end }}

	"{{.M.ModuleName}}/internal/{{$D.Name}}/model"
	{{$D.APIImportPath}}
)

// {{$D.R.MapModelToAPIFunc}} converts a {{$D.R.GORMModel}} object from the internal model
// to a {{$D.R.SingularName}} object in the {{.M.APIAlias}} API format.
func {{$D.R.MapModelToAPIFunc}}({{$D.R.SingularLowerFirst}}M *model.{{$D.R.GORMModel}}) *{{.M.APIAlias}}.{{$D.R.SingularName}} {
	if {{$D.R.SingularLowerFirst}}M == nil {
		return nil
	}
	var {{$D.R.SingularLowerFirst}} {{.M.APIAlias}}.{{$D.R.SingularName}}

	{{$D.R.SingularLowerFirst}}.{{$D.R.SingularName}}ID = {{$D.R.SingularLowerFirst}}M.{{$D.R.SingularName}}ID
	{{$D.R.SingularLowerFirst}}.CreatedAt = timestamppb.New({{$D.R.SingularLowerFirst}}M.CreatedAt)
	{{$D.R.SingularLowerFirst}}.UpdatedAt = timestamppb.New({{$D.R.SingularLowerFirst}}M.UpdatedAt)

{{- range $f := $D.R.Spec.Fields }}
{{- if $f.IsJSON }}
	if len({{$D.R.SingularLowerFirst}}M.{{ $f.Name }}) > 0 {
		var s structpb.Struct
		if err := s.UnmarshalJSON({{$D.R.SingularLowerFirst}}M.{{ $f.Name }}); err == nil {
			{{$D.R.SingularLowerFirst}}.{{ $f.Name }} = &s
		}
	}
{{- else if $f.IsTimestamp }}
	if !{{$D.R.SingularLowerFirst}}M.{{ $f.Name }}.IsZero() {
		{{$D.R.SingularLowerFirst}}.{{ $f.Name }} = timestamppb.New({{$D.R.SingularLowerFirst}}M.{{ $f.Name }})
	}
{{- else }}
	{{$D.R.SingularLowerFirst}}.{{ $f.Name }} = {{$D.R.SingularLowerFirst}}M.{{ $f.Name }}
{{- end }}
{{- end }}

	return &{{$D.R.SingularLowerFirst}}
}

// {{$D.R.MapAPIToModelFunc}} converts a {{$D.R.SingularName}} object from the {{.M.APIAlias}} API format
// to a {{$D.R.GORMModel}} object in the internal model.
func {{$D.R.MapAPIToModelFunc}}({{$D.R.SingularLowerFirst}} *{{.M.APIAlias}}.{{$D.R.SingularName}}) *model.{{$D.R.GORMModel}} {
	if {{$D.R.SingularLowerFirst}} == nil {
		return nil
	}
	var {{$D.R.SingularLowerFirst}}M model.{{$D.R.GORMModel}}

	{{$D.R.SingularLowerFirst}}M.{{$D.R.SingularName}}ID = {{$D.R.SingularLowerFirst}}.{{$D.R.SingularName}}ID
	{{$D.R.SingularLowerFirst}}M.CreatedAt = {{$D.R.SingularLowerFirst}}.CreatedAt.AsTime()
	{{$D.R.SingularLowerFirst}}M.UpdatedAt = {{$D.R.SingularLowerFirst}}.UpdatedAt.AsTime()

{{- range $f := $D.R.Spec.Fields }}
{{- if $f.IsJSON }}
	if {{$D.R.SingularLowerFirst}}.{{ $f.Name }} != nil {
		if b, err := {{$D.R.SingularLowerFirst}}.{{ $f.Name }}.MarshalJSON(); err == nil {
			{{$D.R.SingularLowerFirst}}M.{{ $f.Name }} = b
		}
	}
{{- else if $f.IsTimestamp }}
	if {{$D.R.SingularLowerFirst}}.{{ $f.Name }} != nil {
		{{$D.R.SingularLowerFirst}}M.{{ $f.Name }} = {{$D.R.SingularLowerFirst}}.{{ $f.Name }}.AsTime()
	}
{{- else }}
	{{$D.R.SingularLowerFirst}}M.{{ $f.Name }} = {{$D.R.SingularLowerFirst}}.{{ $f.Name }}
{{- end }}
{{- end }}

	return &{{$D.R.SingularLowerFirst}}M
}
