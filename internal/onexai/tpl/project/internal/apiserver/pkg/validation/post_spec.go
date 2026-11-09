{{- $D := or .Web .MQ .Job -}}
package validation

import (
	"context"
	"fmt"
	{{- if $D.R.Spec.NeedsRegexp }}
	"regexp"
	{{- end }}

	genericvalidation "github.com/onexstack/onexstack/pkg/validation"

	{{$D.APIImportPath}}
)

// Validate{{$D.R.SingularName}}Rules returns a set of validation rules for {{$D.R.SingularLower}}-related requests.
func (v *Validator) Validate{{$D.R.SingularName}}Rules() genericvalidation.Rules {
	return genericvalidation.Rules{
{{- range $f := $D.R.Spec.Fields }}
{{- if $f.HasValidation }}
		"{{ $f.Name }}": func(value any) error {
{{- if $f.IsString }}
			v, ok := value.(string)
			if !ok {
				return nil
			}
{{- if $f.Required }}
			if v == "" {
				return fmt.Errorf("{{ $f.Name }} is required")
			}
{{- end }}
{{- if $f.MaxLength }}
			if len(v) > {{ $f.MaxLength }} {
				return fmt.Errorf("{{ $f.Name }} must be at most {{ $f.MaxLength }} characters")
			}
{{- end }}
{{- if $f.MinLength }}
			if len(v) < {{ $f.MinLength }} {
				return fmt.Errorf("{{ $f.Name }} must be at least {{ $f.MinLength }} characters")
			}
{{- end }}
{{- if $f.Pattern }}
			if !regexp.MustCompile(`{{ $f.Pattern }}`).MatchString(v) {
				return fmt.Errorf("{{ $f.Name }} does not match the required pattern")
			}
{{- end }}
{{- if $f.Enum }}
			switch v {
{{- range $e := $f.Enum }}
			case "{{ $e }}":
{{- end }}
			default:
				return fmt.Errorf("{{ $f.Name }} must be one of [{{ range $i, $e := $f.Enum }}{{ if $i }} {{ end }}{{ $e }}{{ end }}]")
			}
{{- end }}
{{- else if $f.IsNumeric }}
			v, ok := value.({{ $f.Type.Go }})
			if !ok {
				return nil
			}
{{- if $f.Min }}
			if float64(v) < {{ $f.Min }} {
				return fmt.Errorf("{{ $f.Name }} must be at least {{ $f.Min }}")
			}
{{- end }}
{{- if $f.Max }}
			if float64(v) > {{ $f.Max }} {
				return fmt.Errorf("{{ $f.Name }} must be at most {{ $f.Max }}")
			}
{{- end }}
{{- else if $f.IsArray }}
			v, ok := value.([]{{ $f.Type.Go }})
			if !ok {
				return nil
			}
{{- if $f.Required }}
			if len(v) == 0 {
				return fmt.Errorf("{{ $f.Name }} is required")
			}
{{- end }}
{{- end }}
			return nil
		},
{{- end }}
{{- end }}
	}
}

// ValidateCreate{{$D.R.SingularName}}Request validates the fields of a Create{{$D.R.SingularName}}Request.
func (v *Validator) ValidateCreate{{$D.R.SingularName}}Request(ctx context.Context, rq *{{.M.APIAlias}}.Create{{$D.R.SingularName}}Request) error {
	return genericvalidation.ValidateAllFields(rq, v.Validate{{$D.R.SingularName}}Rules())
}

// ValidateUpdate{{$D.R.SingularName}}Request validates the fields of an Update{{$D.R.SingularName}}Request.
func (v *Validator) ValidateUpdate{{$D.R.SingularName}}Request(ctx context.Context, rq *{{.M.APIAlias}}.Update{{$D.R.SingularName}}Request) error {
	return genericvalidation.ValidateAllFields(rq, v.Validate{{$D.R.SingularName}}Rules())
}

// ValidateDelete{{$D.R.SingularName}}Request validates the fields of a Delete{{$D.R.SingularName}}Request.
func (v *Validator) ValidateDelete{{$D.R.SingularName}}Request(ctx context.Context, rq *{{.M.APIAlias}}.Delete{{$D.R.SingularName}}Request) error {
	return genericvalidation.ValidateAllFields(rq, v.Validate{{$D.R.SingularName}}Rules())
}

// ValidateDelete{{$D.R.CollectionName}}Request validates the fields of a Delete{{$D.R.CollectionName}}Request.
func (v *Validator) ValidateDelete{{$D.R.CollectionName}}Request(ctx context.Context, rq *v1.Delete{{$D.R.CollectionName}}Request) error {
    return genericvalidation.ValidateAllFields(rq, v.Validate{{$D.R.SingularName}}Rules())
}

// ValidateGet{{$D.R.SingularName}}Request validates the fields of a Get{{$D.R.SingularName}}Request.
func (v *Validator) ValidateGet{{$D.R.SingularName}}Request(ctx context.Context, rq *{{.M.APIAlias}}.Get{{$D.R.SingularName}}Request) error {
	return genericvalidation.ValidateAllFields(rq, v.Validate{{$D.R.SingularName}}Rules())
}

// ValidateList{{$D.R.SingularName}}Request validates the fields of a List{{$D.R.SingularName}}Request, focusing on selected fields ("Offset" and "Limit").
func (v *Validator) ValidateList{{$D.R.SingularName}}Request(ctx context.Context, rq *{{.M.APIAlias}}.List{{$D.R.SingularName}}Request) error {
	return genericvalidation.ValidateSelectedFields(rq, v.Validate{{$D.R.SingularName}}Rules(), "Offset", "Limit")
}
