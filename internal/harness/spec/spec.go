// Package spec defines the normalized intermediate representation (IR) that
// bridges source descriptions (OpenAPI today, possibly others later) and the
// code-generation templates.
//
// Every source parser (e.g. spec/openapi) reduces its input to *Spec, and every
// *_spec template consumes that *Spec. This single contract keeps generation
// deterministic and testable.
//
// This package is a leaf: it must not import internal/harness/{types,helper,known}
// to avoid import cycles.
package spec

import (
	"fmt"
	"strings"

	"github.com/duke-git/lancet/v2/strutil"
	"github.com/onexstack/onexstack/pkg/ptr"
)

// FieldType is the triple of canonical renderings for a field's type: the Go
// type used in the model struct, the Protobuf type used in the .proto message,
// and the GORM storage type used in the column tag.
type FieldType struct {
	Go    string // e.g. "string", "int64", "time.Time", "[]byte"
	Proto string // e.g. "string", "int64", "google.protobuf.Timestamp", "bytes"
	GORM  string // e.g. "varchar(255)", "bigint", "text", "json", "datetime"
}

// FieldKind discriminates the structural shape of a field.
type FieldKind int

const (
	// KindScalar is a plain scalar (string, integer, number, boolean, time).
	KindScalar FieldKind = iota
	// KindObject is a nested object with its own Fields.
	KindObject
	// KindEnum is a string constrained to an enumerated set.
	KindEnum
	// KindUnion is a oneOf/anyOf discriminated (or undiscriminated) union.
	KindUnion
)

// SpecField is one field of a resource entity or of a nested object.
type SpecField struct {
	// Name is the PascalCase Go field name (e.g. "DisplayName").
	Name string
	// JSONName is the camelCase JSON key (e.g. "displayName").
	JSONName string
	// ColumnName is the snake_case DB column name (e.g. "display_name").
	ColumnName string
	// Type holds the canonical type renderings for the element type.
	Type FieldType
	// Kind discriminates scalar / object / enum / union.
	Kind FieldKind
	// ProtoNumber is the precomputed, stable protobuf field number.
	ProtoNumber int

	// Required marks a NOT NULL column and a required request field.
	Required bool
	// ReadOnly fields are server-managed: excluded from write requests, present
	// in the entity/response and model.
	ReadOnly bool
	// WriteOnly fields are accepted in requests and persisted, but excluded from
	// the entity/response.
	WriteOnly bool

	// PrimaryKey / AutoIncr / Unique / Index are storage constraints.
	PrimaryKey bool
	AutoIncr   bool
	Unique     bool
	Index      bool

	// HasDefault / Default capture the default column value.
	HasDefault bool
	Default    string
	// Comment is the column/field description.
	Comment string

	// Enum lists the allowed values for KindEnum fields.
	Enum []string

	// Validation hints (optional), surfaced as struct-tag/validation rules.
	Min       *float64
	Max       *float64
	MinLength *int64
	MaxLength *int64
	Pattern   string

	// IsArray / IsMap qualify the element type stored in Type.
	IsArray bool
	IsMap   bool

	// Fields holds the nested members for KindObject fields.
	Fields []*SpecField
	// Discriminator / Variants describe a KindUnion.
	Discriminator string
	Variants      []*SpecField
}

// SpecParam is a single HTTP parameter (path / query / header).
type SpecParam struct {
	Name string
	// GoName is the PascalCase Go field name of the generated request message
	// (e.g. "petId" -> "PetId").
	GoName      string
	In          string // "path" | "query" | "header"
	Type        FieldType
	Required    bool
	ProtoNumber int
}

// OpKind classifies an HTTP operation against the standard CRUD shapes.
type OpKind string

const (
	OpCreate           OpKind = "create"
	OpUpdate           OpKind = "update"
	OpDelete           OpKind = "delete"
	OpDeleteCollection OpKind = "delete_collection"
	OpGet              OpKind = "get"
	OpList             OpKind = "list"
	// OpCustom marks a non-CRUD operation (sub-resource, action, multi-segment
	// path). These are emitted into the resource's Expansion interface.
	OpCustom OpKind = "custom"
)

// IsCRUD reports whether the kind is one of the six standard CRUD shapes.
func (k OpKind) IsCRUD() bool { return k != OpCustom }

// ClassifyOperation maps an HTTP method and the number of path segments that
// follow the collection segment to one of the standard CRUD shapes, or
// OpCustom when it does not match any.
//
// restSegments is the count of non-empty path segments after the collection
// segment (e.g. "" → 0, "/{id}" → 1, "/{id}/cancel" → 2).
func ClassifyOperation(method string, restSegments int) OpKind {
	switch strings.ToUpper(method) {
	case "POST":
		if restSegments == 0 {
			return OpCreate
		}
	case "PUT", "PATCH":
		if restSegments == 1 {
			return OpUpdate
		}
	case "DELETE":
		switch restSegments {
		case 0:
			return OpDeleteCollection
		case 1:
			return OpDelete
		}
	case "GET":
		switch restSegments {
		case 0:
			return OpList
		case 1:
			return OpGet
		}
	}
	return OpCustom
}

// SpecOperation is one HTTP operation (method + path) of a resource.
type SpecOperation struct {
	Method string // GET / POST / PUT / PATCH / DELETE
	Path   string // original path, e.g. "/v1/pets/{petId}"
	// Name is the Go/RPC method name, e.g. "GetPet".
	Name string
	// Comment is a short human-readable summary of the operation.
	Comment string
	// RoutePath is the gin-relative route (segments after the collection), with
	// OpenAPI template params {x} converted to :x. E.g. ":petId/adopt".
	RoutePath string
	// Kind classifies the operation against the standard CRUD shapes.
	Kind   OpKind
	Params []*SpecParam
	// Request is the request-body object, or nil when there is no body.
	Request *SpecField
	// Response is the primary 2xx response-body object, or nil when empty.
	Response *SpecField
	// HasBody reports whether the operation accepts a JSON request body.
	HasBody bool
}

// SpecResource is a single REST resource (entity + its operations).
type SpecResource struct {
	// Name is the PascalCase singular resource name (e.g. "Pet").
	Name string
	// PluralName is the PascalCase plural (e.g. "Pets").
	PluralName string
	// Lower is the lowerCamel singular (e.g. "pet").
	Lower string
	// TableName is the physical DB table name (e.g. "mb_apiserver_pet").
	TableName string
	// Fields holds the entity's user-defined fields (system fields such as ID,
	// <Resource>ID and timestamps are rendered literally by templates and are
	// intentionally NOT part of Fields).
	Fields []*SpecField
	// Operations is the set of HTTP operations derived from the OpenAPI paths.
	Operations []*SpecOperation
	// Source records where this resource came from ("openapi" | "kind").
	Source string
}

// Spec is the whole normalized spec produced by a parser.
type Spec struct {
	Resources []*SpecResource
}

// NeedsJSON reports whether any top-level field is stored as an opaque JSON
// column (nested object/array/map/union), requiring the encoding/json import.
func (r *SpecResource) NeedsJSON() bool {
	for _, f := range r.Fields {
		if f.Type.Go == "json.RawMessage" {
			return true
		}
	}
	return false
}

// NeedsStruct reports whether any top-level field maps to google.protobuf.Struct
// (nested object/array/map/union), requiring the struct.proto import.
func (r *SpecResource) NeedsStruct() bool {
	for _, f := range r.Fields {
		if f.Type.Proto == "google.protobuf.Struct" {
			return true
		}
	}
	return false
}

// NeedsRegexp reports whether any field carries a validation pattern, requiring
// the regexp import in the generated validation file.
func (r *SpecResource) NeedsRegexp() bool {
	for _, f := range r.Fields {
		if f.Pattern != "" {
			return true
		}
	}
	return false
}

// WritableFields returns the fields accepted in a create/update request
// (i.e. not read-only).
func (r *SpecResource) WritableFields() []*SpecField {
	out := make([]*SpecField, 0, len(r.Fields))
	for _, f := range r.Fields {
		if !f.ReadOnly {
			out = append(out, f)
		}
	}
	return out
}

// CRUDOperations returns the operations classified as standard CRUD shapes.
func (r *SpecResource) CRUDOperations() []*SpecOperation {
	return r.operationsByKind(true)
}

// ExpansionOperations returns the non-CRUD operations destined for the
// resource's Expansion interface.
func (r *SpecResource) ExpansionOperations() []*SpecOperation {
	return r.operationsByKind(false)
}

func (r *SpecResource) operationsByKind(crud bool) []*SpecOperation {
	out := make([]*SpecOperation, 0, len(r.Operations))
	for _, op := range r.Operations {
		if op.Kind.IsCRUD() == crud {
			out = append(out, op)
		}
	}
	return out
}

// HasCRUDKind reports whether the resource declares the given standard CRUD kind.
func (r *SpecResource) HasCRUDKind(kind OpKind) bool {
	for _, op := range r.Operations {
		if op.Kind == kind {
			return true
		}
	}
	return false
}

// ProtoName returns the lowerCamelCase protobuf field name (e.g. "displayName").
func (f *SpecField) ProtoName() string {
	return strutil.LowerFirst(f.Name)
}

// GoType returns the full Go type for the field, including slice/map wrappers.
// Opaque JSON fields (nested objects/arrays/maps/unions) collapse to a single
// json.RawMessage column rather than a Go slice/map.
func (f *SpecField) GoType() string {
	if f.Type.Go == "json.RawMessage" {
		return "json.RawMessage"
	}
	if f.IsArray {
		return "[]" + f.Type.Go
	}
	if f.IsMap {
		return "map[string]" + f.Type.Go
	}
	return f.Type.Go
}

// ProtoType returns the full Protobuf type for the field, including the
// `repeated` prefix for arrays. Maps and nested objects are rendered as their
// element message name by the caller; here we only qualify scalars.
func (f *SpecField) ProtoType() string {
	if f.IsArray {
		return "repeated " + f.Type.Proto
	}
	if f.IsMap {
		return "map<string, " + f.Type.Proto + ">"
	}
	return f.Type.Proto
}

// APIGoType returns the Go type of the field as generated by protoc-gen-go
// (the API side), including the slice wrapper for arrays and the pointer
// wrapper for well-known message types.
func (f *SpecField) APIGoType() string {
	elem := f.Type.APIGo()
	if f.IsArray {
		return "[]" + elem
	}
	return elem
}

// IsJSON reports whether the field is stored as an opaque json.RawMessage
// column (nested object/array/map/union).
func (f *SpecField) IsJSON() bool {
	return f.Type.Go == "json.RawMessage"
}

// IsTimestamp reports whether the field maps to google.protobuf.Timestamp and
// therefore needs a time.Time <-> *timestamppb.Timestamp conversion.
func (f *SpecField) IsTimestamp() bool {
	return f.Type.Proto == "google.protobuf.Timestamp"
}

// IsString reports whether the field is a Go string scalar (not an array/map).
func (f *SpecField) IsString() bool {
	return f.Type.Go == "string" && !f.IsArray && !f.IsMap
}

// IsNumeric reports whether the field is a signed integer or float scalar.
func (f *SpecField) IsNumeric() bool {
	if f.IsArray || f.IsMap {
		return false
	}
	switch f.Type.Go {
	case "int32", "int64", "float32", "float64":
		return true
	}
	return false
}

// HasValidation reports whether the field carries any validation hint worth
// emitting as a request-validation rule.
func (f *SpecField) HasValidation() bool {
	return (f.Required && !f.ReadOnly) || f.MaxLength != nil || f.MinLength != nil ||
		f.Min != nil || f.Max != nil || f.Pattern != "" || len(f.Enum) > 0
}

// APIGo returns the Go type for a single protobuf type name, as emitted by
// protoc-gen-go. Well-known types map to their pointer Go types.
func (t FieldType) APIGo() string {
	switch t.Proto {
	case "string":
		return "string"
	case "int32":
		return "int32"
	case "int64":
		return "int64"
	case "uint32":
		return "uint32"
	case "uint64":
		return "uint64"
	case "bool":
		return "bool"
	case "float":
		return "float32"
	case "double":
		return "float64"
	case "bytes":
		return "[]byte"
	case "google.protobuf.Timestamp":
		return "*timestamppb.Timestamp"
	case "google.protobuf.Struct":
		return "*structpb.Struct"
	case "google.protobuf.Empty":
		return "*emptypb.Empty"
	default:
		return "*" + t.Proto
	}
}

// GormTag returns the content of the gorm struct tag (without backticks), e.g.
// "column:name;type:text;not null;comment:...".
func (f *SpecField) GormTag() string {
	var parts []string

	parts = append(parts, "column:"+f.ColumnName)
	if f.Type.GORM != "" {
		parts = append(parts, "type:"+f.Type.GORM)
	}
	if f.Type.GORM == "json" {
		parts = append(parts, "serializer:json")
	}
	if f.PrimaryKey {
		parts = append(parts, "primaryKey")
	}
	if f.AutoIncr {
		parts = append(parts, "autoIncrement:true")
	}
	if f.Required {
		parts = append(parts, "not null")
	}
	if f.Unique {
		parts = append(parts, "uniqueIndex")
	}
	if f.Index {
		parts = append(parts, "index")
	}
	if f.HasDefault {
		parts = append(parts, "default:"+f.Default)
	}
	if f.Comment != "" {
		parts = append(parts, "comment:"+sanitizeTagValue(f.Comment))
	}
	if maxLen := ptr.From(f.MaxLength); maxLen > 0 && f.Type.GORM == "varchar" {
		parts = append(parts, fmt.Sprintf("size:%d", maxLen))
	}

	return strings.Join(parts, ";")
}

// sanitizeTagValue escapes characters that would break a struct-tag value.
func sanitizeTagValue(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	return strings.TrimSpace(s)
}

// HasPathParams reports whether the operation has any path parameters.
func (o *SpecOperation) HasPathParams() bool {
	for _, p := range o.Params {
		if p.In == "path" {
			return true
		}
	}
	return false
}

// HasQueryParams reports whether the operation has any query parameters.
func (o *SpecOperation) HasQueryParams() bool {
	for _, p := range o.Params {
		if p.In == "query" {
			return true
		}
	}
	return false
}

// IrisRoutePath returns the route path with gin-style :param converted to
// iris-style {param}. E.g. ":petId/adopt" -> "{petId}/adopt".
func (o *SpecOperation) IrisRoutePath() string {
	segs := strings.Split(o.RoutePath, "/")
	for i, seg := range segs {
		if strings.HasPrefix(seg, ":") {
			segs[i] = "{" + strings.TrimPrefix(seg, ":") + "}"
		}
	}
	return strings.Join(segs, "/")
}

// BindFunc returns the core.Handle*Request helper to bind this operation's
// request from an HTTP request, based on its parameter/body shape.
func (o *SpecOperation) BindFunc() string {
	switch {
	case o.HasBody && o.HasPathParams():
		return "HandleAllRequest"
	case o.HasBody:
		return "HandleJSONRequest"
	case o.HasPathParams():
		return "HandleUriRequest"
	case o.HasQueryParams():
		return "HandleQueryRequest"
	default:
		return "HandleJSONRequest"
	}
}
