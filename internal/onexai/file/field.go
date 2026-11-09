package file

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"

	"mvdan.cc/gofumpt/format"
)

// FieldSpec describes a single model struct field to be added incrementally.
// It is a minimal, framework-agnostic struct so the file package does not depend
// on the spec package.
type FieldSpec struct {
	// Name is the PascalCase Go field name (e.g. "Email").
	Name string
	// GoType is the Go type used in the model struct (e.g. "string", "int64").
	GoType string
	// GormTag is the gorm struct tag body (e.g. "column:email;type:varchar(255)").
	GormTag string
	// JSONName is the JSON key (e.g. "email").
	JSONName string
}

// AddStructFields appends missing fields to the named struct in filePath. It
// only ever adds fields that are not already present (matched by field name);
// existing fields are never reordered, rewritten or removed, so a field deleted
// from the proto source is preserved in the model. It is a no-op when all
// fields already exist.
func (fm *FileManager) AddStructFields(filePath, structName string, fields []FieldSpec) error {
	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, filePath, nil, parser.AllErrors|parser.ParseComments)
	if err != nil {
		return err
	}

	structType, err := findStructType(node, structName)
	if err != nil {
		return err
	}

	existing := structFieldNames(structType)
	var added []*ast.Field
	for _, f := range fields {
		if _, ok := existing[f.Name]; ok {
			continue
		}
		added = append(added, buildStructField(f))
		existing[f.Name] = struct{}{}
	}
	if len(added) == 0 {
		return nil
	}

	structType.Fields.List = append(structType.Fields.List, added...)

	oldSRC, err := os.ReadFile(filePath)
	if err != nil {
		return err
	}

	var buf bytes.Buffer
	if err := printer.Fprint(&buf, fset, node); err != nil {
		return err
	}

	if bytes.Equal(oldSRC, buf.Bytes()) {
		return nil
	}

	formatted, err := format.Source(buf.Bytes(), format.Options{})
	if err != nil {
		return err
	}

	if err := os.WriteFile(filePath, formatted, 0o644); err != nil {
		return err
	}

	fm.Print(Updated, filePath)
	return nil
}

// findStructType returns the StructType named structName in file, or an error
// when it does not exist.
func findStructType(file *ast.File, structName string) (*ast.StructType, error) {
	for _, decl := range file.Decls {
		genDecl, ok := decl.(*ast.GenDecl)
		if !ok || genDecl.Tok != token.TYPE {
			continue
		}
		for _, spec := range genDecl.Specs {
			typeSpec, ok := spec.(*ast.TypeSpec)
			if !ok || typeSpec.Name.Name != structName {
				continue
			}
			structType, ok := typeSpec.Type.(*ast.StructType)
			if !ok {
				return nil, fmt.Errorf("type %q is not a struct", structName)
			}
			return structType, nil
		}
	}
	return nil, fmt.Errorf("struct %q not found", structName)
}

// structFieldNames returns the set of field names declared in a struct.
func structFieldNames(structType *ast.StructType) map[string]struct{} {
	names := make(map[string]struct{})
	for _, field := range structType.Fields.List {
		for _, name := range field.Names {
			names[name.Name] = struct{}{}
		}
	}
	return names
}

// buildStructField builds an ast.Field with a gorm/json struct tag.
func buildStructField(f FieldSpec) *ast.Field {
	// The struct tag is a raw-string literal (backticks) so embedded quotes need
	// no escaping in the AST source.
	tag := fmt.Sprintf("`gorm:\"%s\" json:\"%s\"`", f.GormTag, f.JSONName)
	return &ast.Field{
		Names: []*ast.Ident{ast.NewIdent(f.Name)},
		Type:  ast.NewIdent(f.GoType),
		Tag:   &ast.BasicLit{Kind: token.STRING, Value: tag},
	}
}
