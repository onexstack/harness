{{- $D := or .Web .MQ .Job -}}
package validation

import (
	"context"

	genericvalidation "github.com/onexstack/onexstack/pkg/validation"

	"{{.M.ModuleName}}/internal/pkg/errno"
	{{$D.APIImportPath}}
)

// Validate{{$D.R.SingularName}}Rules returns a set of validation rules for {{$D.R.SingularLower}}-related requests.
func (v *Validator) Validate{{$D.R.SingularName}}Rules() genericvalidation.Rules {
	return genericvalidation.Rules{
		"Offset": func(value any) error {
			if value.(int64) < 0 {
				return errno.ErrInvalidArgument.WithMessage("offset must be >= 0")
			}
			return nil
		},
		"Limit": func(value any) error {
			if value.(int64) <= 0 || value.(int64) > 100 {
				return errno.ErrInvalidArgument.WithMessage("limit must be between 1 and 100")
			}
			return nil
		},
		// TODO: add rules for resource fields (required, enum/range, string length).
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
