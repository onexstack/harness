// Package openapi parses an OpenAPI 3.0/3.1 document into the normalized spec IR.
package openapi

import (
	"fmt"
	"sort"
	"strings"

	"github.com/duke-git/lancet/v2/strutil"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/gobuffalo/flect"

	"code.feizaonet.com/ai/harness/internal/harness/spec"
)

// Parse loads an OpenAPI 3.0/3.1 document from path and reduces it to *spec.Spec.
func Parse(path string) (*spec.Spec, error) {
	loader := openapi3.NewLoader()
	doc, err := loader.LoadFromFile(path)
	if err != nil {
		return nil, fmt.Errorf("load openapi spec: %w", err)
	}
	if err := loader.ResolveRefsIn(doc, nil); err != nil {
		return nil, fmt.Errorf("resolve $ref in openapi spec: %w", err)
	}

	p := &parser{doc: doc}
	return p.build()
}

type parser struct {
	doc *openapi3.T
}

// operation is a flattened path+method+operation triple.
type operation struct {
	method string
	path   string
	op     *openapi3.Operation
}

func (p *parser) build() (*spec.Spec, error) {
	// Group operations by collection path segment (the resource).
	byResource := map[string][]operation{}
	var resourceOrder []string

	for _, path := range sortedPaths(p.doc.Paths) {
		pathItem := p.doc.Paths.Value(path)
		if pathItem == nil {
			continue
		}
		seg := collectionSegment(path)
		if seg == "" {
			continue
		}
		key := strings.ToLower(seg)
		if _, ok := byResource[key]; !ok {
			resourceOrder = append(resourceOrder, key)
		}
		for _, method := range sortedMethods(pathItem) {
			op := pathItem.GetOperation(method)
			if op == nil {
				continue
			}
			byResource[key] = append(byResource[key], operation{method: method, path: path, op: op})
		}
	}

	out := &spec.Spec{}
	for _, key := range resourceOrder {
		ops := byResource[key]
		if len(ops) == 0 {
			continue
		}
		res, err := p.buildResource(key, ops)
		if err != nil {
			return nil, err
		}
		out.Resources = append(out.Resources, res)
	}
	return out, nil
}

// buildResource assembles one SpecResource from its operations.
func (p *parser) buildResource(segKey string, ops []operation) (*spec.SpecResource, error) {
	name := toSingular(segKey)
	res := &spec.SpecResource{
		Name:       name,
		PluralName: flect.Pluralize(name),
		Lower:      strutil.LowerFirst(name),
		TableName:  "", // filled by the generator from binary+lower
		Source:     "openapi",
	}

	// 1. Entity fields: prefer the named component schema, then fall back to
	//    merging request/response object fields across operations.
	entity := p.findEntitySchema(name, ops)
	res.Fields = p.extractEntityFields(entity, ops)
	assignProtoNumbers(res.Fields, 4)

	// 2. Operations.
	for _, op := range ops {
		res.Operations = append(res.Operations, p.toOperation(op))
	}

	return res, nil
}

// findEntitySchema locates the canonical entity schema for a resource.
func (p *parser) findEntitySchema(name string, ops []operation) *openapi3.Schema {
	candidates := []string{
		name,
		flect.Pluralize(name),
		strutil.LowerFirst(name),
	}
	for _, c := range candidates {
		if ref, ok := p.doc.Components.Schemas[c]; ok && ref != nil && ref.Value != nil {
			if isObjectSchema(ref.Value) {
				return ref.Value
			}
		}
	}
	return nil
}

// extractEntityFields returns the entity's user fields from the entity schema,
// or by merging request/response schemas when no component schema exists.
// Fields that duplicate the injected system fields (id / createdAt / updatedAt)
// are dropped so they are not emitted twice.
func (p *parser) extractEntityFields(entity *openapi3.Schema, ops []operation) []*spec.SpecField {
	var fields []*spec.SpecField
	if entity != nil {
		fields = p.objectFields(entity)
	} else {
		merged := map[string]*spec.SpecField{}
		var order []string
		add := func(fs []*spec.SpecField) {
			for _, f := range fs {
				if _, ok := merged[f.JSONName]; !ok {
					merged[f.JSONName] = f
					order = append(order, f.JSONName)
				}
			}
		}
		for _, op := range ops {
			if s := p.responseSchema(op.op); s != nil && s.Value != nil {
				add(p.objectFields(s.Value))
			}
			if s := p.requestSchema(op.op); s != nil && s.Value != nil {
				add(p.objectFields(s.Value))
			}
		}
		sort.Strings(order)
		fields = make([]*spec.SpecField, 0, len(order))
		for _, k := range order {
			fields = append(fields, merged[k])
		}
	}

	out := make([]*spec.SpecField, 0, len(fields))
	for _, f := range fields {
		if isSystemFieldName(f.JSONName) {
			continue
		}
		out = append(out, f)
	}
	return out
}

// isSystemFieldName reports whether a JSON field name collides with one of the
// injected system fields (resource id / created_at / updated_at).
func isSystemFieldName(jsonName string) bool {
	switch jsonName {
	case "id", "createdAt", "updatedAt":
		return true
	}
	return false
}

// toOperation converts one path operation into a SpecOperation.
func (p *parser) toOperation(op operation) *spec.SpecOperation {
	so := &spec.SpecOperation{
		Method:    strings.ToUpper(op.method),
		Path:      op.path,
		Name:      operationName(op.op, op.method, op.path),
		Comment:   op.op.Summary,
		RoutePath: ginRoutePath(op.path),
		Kind:      spec.ClassifyOperation(op.method, restSegmentCount(op.path)),
	}

	for _, pref := range op.op.Parameters {
		if pref == nil || pref.Value == nil {
			continue
		}
		param := pref.Value
		so.Params = append(so.Params, &spec.SpecParam{
			Name:     param.Name,
			GoName:   strutil.UpperFirst(strutil.CamelCase(param.Name)),
			In:       param.In,
			Type:     fieldTypeFromSchema(param.Schema),
			Required: param.Required,
		})
	}

	if s := p.requestSchema(op.op); s != nil && s.Value != nil {
		so.Request = &spec.SpecField{
			Name:   so.Name + "Request",
			Kind:   spec.KindObject,
			Fields: p.objectFields(s.Value),
		}
		so.HasBody = true
	}

	if s := p.responseSchema(op.op); s != nil && s.Value != nil {
		so.Response = &spec.SpecField{
			Name:   so.Name + "Response",
			Kind:   spec.KindObject,
			Fields: p.objectFields(s.Value),
		}
	}

	return so
}

// objectFields flattens an object schema (including allOf) into an ordered field
// slice. Properties are sorted by JSON name for deterministic output; allOf
// members contribute their properties first, with direct properties overriding.
func (p *parser) objectFields(schema *openapi3.Schema) []*spec.SpecField {
	if schema == nil {
		return nil
	}

	merged := map[string]*spec.SpecField{}
	var order []string
	required := map[string]bool{}

	set := func(jsonName string, f *spec.SpecField, req bool) {
		if _, ok := merged[jsonName]; !ok {
			order = append(order, jsonName)
		}
		merged[jsonName] = f
		required[jsonName] = req
	}

	// allOf members are the base; direct properties override them.
	for _, sub := range schema.AllOf {
		if sub == nil || sub.Value == nil {
			continue
		}
		for _, name := range sortedSchemaKeys(sub.Value.Properties) {
			ref := sub.Value.Properties[name]
			set(name, p.schemaToField(name, ref, contains(sub.Value.Required, name)), contains(sub.Value.Required, name))
		}
	}

	for _, name := range sortedSchemaKeys(schema.Properties) {
		ref := schema.Properties[name]
		req := contains(schema.Required, name)
		set(name, p.schemaToField(name, ref, req), req)
	}

	sort.Strings(order)
	out := make([]*spec.SpecField, 0, len(order))
	for _, k := range order {
		f := merged[k]
		f.Required = required[k]
		out = append(out, f)
	}
	return out
}

// schemaToField converts one schema (property) into a SpecField, recursing into
// nested objects/arrays/maps and resolving $refs.
func (p *parser) schemaToField(jsonName string, ref *openapi3.SchemaRef, req bool) *spec.SpecField {
	f := &spec.SpecField{
		Name:       strutil.UpperFirst(strutil.CamelCase(jsonName)),
		JSONName:   jsonName,
		ColumnName: strutil.SnakeCase(jsonName),
		Kind:       spec.KindScalar,
	}

	if ref == nil {
		return f
	}
	if ref.Ref != "" && ref.Value == nil {
		// A $ref not resolved (e.g. remote): fall back to a free-form field.
		f.Type = spec.FieldType{Go: "any", Proto: "google.protobuf.Struct", GORM: "json"}
		return f
	}
	schema := ref.Value
	if schema == nil {
		return f
	}

	f.Required = req || contains(schema.Required, jsonName)
	f.ReadOnly = schema.ReadOnly
	f.WriteOnly = schema.WriteOnly
	f.Comment = schema.Description
	if schema.Default != nil {
		f.HasDefault = true
		f.Default = fmt.Sprintf("%v", schema.Default)
	}
	f.Min = schema.Min
	f.Max = schema.Max
	if schema.MaxLength != nil {
		n := int64(*schema.MaxLength)
		f.MaxLength = &n
	}
	if schema.MinLength > 0 {
		n := int64(schema.MinLength)
		f.MinLength = &n
	}
	f.Pattern = schema.Pattern

	// enum
	if len(schema.Enum) > 0 {
		f.Kind = spec.KindEnum
		f.Enum = enumToStrings(schema.Enum)
		ft := spec.MapOpenAPIType(firstType(schema), schema.Format)
		if ft.Go == "" {
			ft = spec.FieldType{Go: "string", Proto: "string", GORM: "varchar(255)"}
		}
		f.Type = ft
		return f
	}

	// oneOf / anyOf -> union
	if len(schema.OneOf) > 0 || len(schema.AnyOf) > 0 {
		f.Kind = spec.KindUnion
		f.Type = spec.FieldType{Go: "any", Proto: "google.protobuf.Struct", GORM: "json"}
		if schema.Discriminator != nil {
			f.Discriminator = schema.Discriminator.PropertyName
			refs := schema.OneOf
			if len(refs) == 0 {
				refs = schema.AnyOf
			}
			for _, v := range refs {
				if v == nil {
					continue
				}
				f.Variants = append(f.Variants, &spec.SpecField{
					Name: strutil.UpperFirst(strutil.CamelCase(refName(v))),
					Kind: spec.KindObject,
				})
			}
		}
		return f
	}

	t := firstType(schema)

	// array
	if t == "array" || schema.Items != nil {
		f.IsArray = true
		item := schema.Items
		if item != nil && item.Value != nil && isObjectSchema(item.Value) {
			// array of objects -> opaque JSON column + repeated Struct
			f.Kind = spec.KindObject
			f.Type = spec.FieldType{Go: "json.RawMessage", Proto: "google.protobuf.Struct", GORM: "json"}
			f.Fields = p.objectFields(item.Value)
			assignProtoNumbers(f.Fields, 1)
		} else {
			f.Type = fieldTypeFromSchema(item)
			f.Kind = spec.KindScalar
		}
		return f
	}

	// map / additionalProperties
	if ap := schema.AdditionalProperties; ap.Has != nil || ap.Schema != nil {
		f.IsMap = true
		if ap.Schema != nil && ap.Schema.Value != nil && isObjectSchema(ap.Schema.Value) {
			f.Kind = spec.KindObject
			f.Type = spec.FieldType{Go: "json.RawMessage", Proto: "google.protobuf.Struct", GORM: "json"}
			f.Fields = p.objectFields(ap.Schema.Value)
			assignProtoNumbers(f.Fields, 1)
		} else {
			f.Type = fieldTypeFromSchema(ap.Schema)
			f.Kind = spec.KindScalar
		}
		return f
	}

	// object
	if t == "object" || len(schema.Properties) > 0 || len(schema.AllOf) > 0 {
		f.Kind = spec.KindObject
		f.Type = spec.FieldType{Go: "json.RawMessage", Proto: "google.protobuf.Struct", GORM: "json"}
		f.Fields = p.objectFields(schema)
		assignProtoNumbers(f.Fields, 1)
		return f
	}

	// scalar
	f.Kind = spec.KindScalar
	f.Type = fieldTypeFromSchema(ref)
	return f
}

// fieldTypeFromSchema maps a schema ref to a FieldType (scalar element type).
func fieldTypeFromSchema(ref *openapi3.SchemaRef) spec.FieldType {
	if ref == nil || ref.Value == nil {
		return spec.FieldType{Go: "string", Proto: "string", GORM: "text"}
	}
	s := ref.Value
	if s.Items != nil {
		return fieldTypeFromSchema(s.Items)
	}
	return spec.MapOpenAPIType(firstType(s), s.Format)
}

// requestSchema returns the JSON request-body schema of an operation, if any.
func (p *parser) requestSchema(op *openapi3.Operation) *openapi3.SchemaRef {
	if op.RequestBody == nil || op.RequestBody.Value == nil {
		return nil
	}
	return jsonSchema(op.RequestBody.Value.Content)
}

// responseSchema returns the primary 2xx JSON response schema of an operation.
func (p *parser) responseSchema(op *openapi3.Operation) *openapi3.SchemaRef {
	if op.Responses == nil {
		return nil
	}
	for _, status := range []string{"200", "201", "202", "204"} {
		ref := op.Responses.Value(status)
		if ref == nil || ref.Value == nil {
			continue
		}
		if s := jsonSchema(ref.Value.Content); s != nil {
			return s
		}
	}
	return nil
}

// jsonSchema extracts the schema from the first media type carrying one.
func jsonSchema(content openapi3.Content) *openapi3.SchemaRef {
	for _, mt := range content {
		if mt != nil && mt.Schema != nil {
			return mt.Schema
		}
	}
	return nil
}

// operationName derives a Go/RPC method name from operationId, or from
// method+path when operationId is absent.
func operationName(op *openapi3.Operation, method, path string) string {
	if op.OperationID != "" {
		return sanitizeIdent(strutil.UpperFirst(op.OperationID))
	}
	return sanitizeIdent(strutil.UpperFirst(strings.ToLower(method)) + pathToName(path))
}

func pathToName(path string) string {
	var b strings.Builder
	for _, seg := range strings.Split(strings.Trim(path, "/"), "/") {
		seg = strings.Trim(seg, "{}")
		b.WriteString(strutil.UpperFirst(strutil.CamelCase(seg)))
	}
	return b.String()
}

func sanitizeIdent(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// assignProtoNumbers assigns stable, sequential protobuf field numbers starting
// at base, recursing into nested objects.
func assignProtoNumbers(fields []*spec.SpecField, base int) {
	n := base
	for _, f := range fields {
		f.ProtoNumber = n
		n++
		if len(f.Fields) > 0 {
			assignProtoNumbers(f.Fields, 1)
		}
	}
}

// --- small helpers ---

func collectionSegment(path string) string {
	for _, seg := range strings.Split(strings.Trim(path, "/"), "/") {
		if seg == "" || strings.HasPrefix(seg, "{") {
			continue
		}
		if isVersionSegment(seg) {
			continue
		}
		return seg
	}
	return ""
}

// restSegmentCount returns the number of non-empty path segments that follow the
// collection segment. It drives CRUD-vs-custom classification.
func restSegmentCount(path string) int {
	segs := strings.Split(strings.Trim(path, "/"), "/")
	found := false
	count := 0
	for _, seg := range segs {
		if seg == "" {
			continue
		}
		if !found {
			if strings.HasPrefix(seg, "{") {
				continue
			}
			if isVersionSegment(seg) {
				continue
			}
			found = true
			continue
		}
		count++
	}
	return count
}

// ginRoutePath returns the gin-relative route (segments after the collection
// segment) with OpenAPI template params {x} converted to :x.
func ginRoutePath(path string) string {
	segs := strings.Split(strings.Trim(path, "/"), "/")
	found := false
	out := make([]string, 0, len(segs))
	for _, seg := range segs {
		if seg == "" {
			continue
		}
		if !found {
			if strings.HasPrefix(seg, "{") {
				continue
			}
			if isVersionSegment(seg) {
				continue
			}
			found = true
			continue
		}
		if strings.HasPrefix(seg, "{") {
			out = append(out, ":"+strings.TrimSuffix(strings.TrimPrefix(seg, "{"), "}"))
		} else {
			out = append(out, seg)
		}
	}
	return strings.Join(out, "/")
}

func isVersionSegment(s string) bool {
	if strings.EqualFold(s, "api") {
		return true
	}
	if len(s) >= 2 && (s[0] == 'v' || s[0] == 'V') {
		rest := s[1:]
		for _, r := range rest {
			if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')) {
				return false
			}
		}
		return true
	}
	return false
}

func isObjectSchema(s *openapi3.Schema) bool {
	if s == nil {
		return false
	}
	if t := firstType(s); t == "object" {
		return true
	}
	return len(s.Properties) > 0 || len(s.AllOf) > 0
}

func firstType(schema *openapi3.Schema) string {
	if schema == nil || schema.Type == nil {
		return ""
	}
	slice := schema.Type.Slice()
	for _, t := range slice {
		if t != "null" {
			return t
		}
	}
	if len(slice) > 0 {
		return slice[0]
	}
	return ""
}

func refName(ref *openapi3.SchemaRef) string {
	if ref == nil || ref.Ref == "" {
		return ""
	}
	parts := strings.Split(strings.TrimPrefix(ref.Ref, "#/"), "/")
	if len(parts) == 0 {
		return ""
	}
	return parts[len(parts)-1]
}

func enumToStrings(enum []any) []string {
	out := make([]string, 0, len(enum))
	for _, e := range enum {
		out = append(out, fmt.Sprintf("%v", e))
	}
	return out
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func sortedSchemaKeys(m openapi3.Schemas) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func sortedPaths(p *openapi3.Paths) []string {
	keys := make([]string, 0, p.Len())
	for k := range p.Map() {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func sortedMethods(pi *openapi3.PathItem) []string {
	m := pi.Operations()
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// toSingular converts an identifier (path segment or component name) to its
// PascalCase singular form.
func toSingular(name string) string {
	if name == "" {
		return ""
	}
	name = strings.TrimSuffix(name, "Response")
	name = strings.TrimSuffix(name, "Request")
	singular := flect.Singularize(name)
	return strutil.UpperFirst(strutil.CamelCase(singular))
}
