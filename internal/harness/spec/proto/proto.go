// Package proto extracts field metadata from protoc-generated .pb.go files so
// the sync-proto command can incrementally sync newly added scalar fields into
// model structs. It is the protobuf counterpart of spec/openapi: both reduce a
// source description to []*spec.SpecField.
package proto

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"

	"github.com/duke-git/lancet/v2/strutil"

	"code.feizaonet.com/ai/harness/internal/harness/spec"
)

// gormTypeFor maps a protoc-gen-go scalar Go type to its GORM column type.
var gormTypeFor = map[string]string{
	"string":  "varchar(255)",
	"int32":   "int",
	"int64":   "bigint",
	"uint32":  "int unsigned",
	"uint64":  "bigint unsigned",
	"bool":    "boolean",
	"float32": "float",
	"float64": "double",
	"[]byte":  "blob",
}

// scalarGoTypes is the set of Go scalar types that are safe to sync into a
// model struct. Pointer, slice-of-message and map types are excluded because
// they require hand-written (de)serialization.
var scalarGoTypes = map[string]bool{
	"string": true, "int32": true, "int64": true, "uint32": true, "uint64": true,
	"bool": true, "float32": true, "float64": true, "[]byte": true,
}

// Parse reads a protoc-gen-go generated file and returns the scalar fields of
// the given message as spec.SpecField values. Non-scalar fields (nested
// messages, repeated messages, maps, timestamps) are skipped.
func Parse(pbGoFile, messageName string) ([]*spec.SpecField, error) {
	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, pbGoFile, nil, parser.AllErrors)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", pbGoFile, err)
	}

	structType, err := findMessageStruct(node, messageName)
	if err != nil {
		return nil, err
	}

	var fields []*spec.SpecField
	for _, field := range structType.Fields.List {
		if len(field.Names) == 0 {
			// Embedded field (e.g. protobuf internal state); skip.
			continue
		}
		goType := fieldGoType(field)
		if goType == "" || !scalarGoTypes[goType] {
			continue
		}

		name := field.Names[0].Name
		jsonName := jsonTagName(field)
		if jsonName == "" {
			jsonName = strutil.LowerFirst(name)
		}

		fields = append(fields, &spec.SpecField{
			Name:       name,
			JSONName:   jsonName,
			ColumnName: strutil.SnakeCase(name),
			Type:       spec.FieldType{Go: goType, GORM: gormTypeFor[goType]},
			Kind:       spec.KindScalar,
		})
	}
	return fields, nil
}

// findMessageStruct returns the StructType for the named message.
func findMessageStruct(file *ast.File, messageName string) (*ast.StructType, error) {
	for _, decl := range file.Decls {
		genDecl, ok := decl.(*ast.GenDecl)
		if !ok || genDecl.Tok != token.TYPE {
			continue
		}
		for _, s := range genDecl.Specs {
			typeSpec, ok := s.(*ast.TypeSpec)
			if !ok || typeSpec.Name.Name != messageName {
				continue
			}
			structType, ok := typeSpec.Type.(*ast.StructType)
			if !ok {
				return nil, fmt.Errorf("message %q is not a struct", messageName)
			}
			return structType, nil
		}
	}
	return nil, fmt.Errorf("message %q not found in %s", messageName, file.Name)
}

// fieldGoType returns the Go type string of a field, or "" for unsupported
// (pointer/slice-of-message/map) types.
func fieldGoType(field *ast.Field) string {
	switch t := field.Type.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.ArrayType:
		// Only []byte is supported as a scalar; other slices are messages.
		if ident, ok := t.Elt.(*ast.Ident); ok && ident.Name == "byte" {
			return "[]byte"
		}
	}
	return ""
}

// jsonTagName extracts the json key from a struct tag, or "" when absent.
func jsonTagName(field *ast.Field) string {
	if field.Tag == nil {
		return ""
	}
	tag := field.Tag.Value
	// tag is a quoted string like `json:"email,omitempty" protobuf:"..."`.
	for _, part := range strings.Split(strings.Trim(tag, "`"), " ") {
		part = strings.TrimSpace(part)
		if !strings.HasPrefix(part, "json:") {
			continue
		}
		value := strings.Trim(part[len("json:"):], `"`)
		name, _, _ := strings.Cut(value, ",")
		return name
	}
	return ""
}
