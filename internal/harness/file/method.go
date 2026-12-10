package file

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"code.feizaonet.com/ai/harness/internal/harness/known"
	"code.feizaonet.com/ai/harness/internal/harness/types"
)

type RESTFactory interface {
	GetR() *types.RESTGen
	GetProj() *types.Project
	GetClients() []string
}

func (fm *FileManager) AddNewGRPCMethod(ws *types.WebServer) error {
	kind, grpcServiceName := ws.R.SingularName, ws.GRPCServiceName

	filePath := ws.Proj.Join(ws.APIDir(), ws.Name+".proto")
	// Protos are compiled with PROJ_ROOT_DIR as the proto path, so imports are
	// rooted at the module: pkg/api/<component>/<version>/<kind>.proto.
	importPath := filepath.Join("pkg", "api", ws.Name, ws.Proj.M.APIVersion, ws.R.SingularLower+".proto")

	b, err := os.ReadFile(filePath)
	if err != nil {
		return err
	}

	updated, changed, err := applyUpdates(string(b), kind, grpcServiceName, importPath)
	if err != nil {
		return err
	}
	if !changed {
		return nil
	}

	if err := backupFile(filePath, b); err != nil {
		return err
	}
	if err := os.WriteFile(filePath, []byte(updated), 0o644); err != nil {
		return err
	}

	return nil
}

// AddCustomRPCMethods appends non-CRUD (Expansion) RPC declarations to the
// service's proto, mirroring the CRUD injection but for arbitrary operation
// names derived from the parsed OpenAPI spec. For grpc-gateway it also emits
// the google.api.http annotation so the gateway routes match the OpenAPI paths.
func (fm *FileManager) AddCustomRPCMethods(ws *types.WebServer) error {
	if ws.R.Spec == nil {
		return nil
	}
	ops := ws.R.Spec.ExpansionOperations()
	if len(ops) == 0 {
		return nil
	}

	filePath := ws.Proj.Join(ws.APIDir(), ws.Name+".proto")
	b, err := os.ReadFile(filePath)
	if err != nil {
		return err
	}

	gateway := ws.WebFramework == known.WebFrameworkGRPCGateway
	updated, changed, err := addCustomRPCs(string(b), ws.GRPCServiceName, ops, gateway)
	if err != nil {
		return err
	}
	if !changed {
		return nil
	}

	if err := backupFile(filePath, b); err != nil {
		return err
	}
	return os.WriteFile(filePath, []byte(updated), 0o644)
}

func (fm *FileManager) AddNewMethod(layer string, filePath string, rf RESTFactory, importPath string) error {
	// Load and parse the source file.
	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, filePath, nil, parser.AllErrors|parser.ParseComments)
	if err != nil {
		return err
	}

	// Modify the AST nodes.
	modifyAST(layer, node, rf)
	// Add the import.
	if layer == "biz" {
		addImport(node, fmt.Sprintf(
			`%s%s "%s"`,
			strings.ToLower(rf.GetR().SingularName),
			rf.GetProj().M.APIVersion,
			importPath,
		), importPath)
	}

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

	formatted, err := format.Source(buf.Bytes())
	if err != nil {
		return err
	}

	if err := os.WriteFile(filePath, formatted, 0o644); err != nil {
		return err
	}

	fm.Print(Updated, filePath)
	return nil
}

func modifyAST(layer string, node *ast.File, rf RESTFactory) {
	kind, version := rf.GetR().SingularName, rf.GetProj().M.APIVersion
	if layer == "store" {
		addMethodToInterface(node, "IStore", kind, kind+"Store", "// aaa")
		addMethodToStruct(node, layer, rf)
		return
	}

	methodName := fmt.Sprintf("%s%s", kind, strings.ToUpper(version))
	aliasType := fmt.Sprintf("%s%s", strings.ToLower(kind), version)
	returnType := fmt.Sprintf("%s.%sBiz", aliasType, kind)
	addMethodToInterface(node, "IBiz", methodName, returnType, "// bbb")
	addMethodToStruct(node, layer, rf)
}

func addMethodToInterface(node *ast.File, interfaceName, methodName, returnType, comment string) {
	for _, decl := range node.Decls {
		genDecl, ok := decl.(*ast.GenDecl)
		if !ok || genDecl.Tok != token.TYPE {
			continue
		}

		for _, spec := range genDecl.Specs {
			typeSpec, ok := spec.(*ast.TypeSpec)
			if !ok || typeSpec.Name.Name != interfaceName {
				continue
			}

			interfaceType, ok := typeSpec.Type.(*ast.InterfaceType)
			if !ok {
				continue
			}

			// Check whether the method already exists.
			for _, field := range interfaceType.Methods.List {
				for _, name := range field.Names {
					if name.Name == methodName {
						return
					}
				}
			}

			// Create a new method declaration (the key fix).
			newMethod := &ast.Field{
				Doc: &ast.CommentGroup{ // Use Doc instead of Comment.
					List: []*ast.Comment{{Text: comment}},
				},
				Names: []*ast.Ident{
					{
						Name:    methodName,
						NamePos: token.Pos(1),
						Obj: &ast.Object{
							Kind: ast.Fun,
							Name: methodName,
						},
					},
				},
				Type: &ast.FuncType{
					Params: &ast.FieldList{}, // No parameters.
					Results: &ast.FieldList{ // The return value is attached directly to the method name.
						List: []*ast.Field{
							{Type: ast.NewIdent(returnType)},
						},
					},
				},
			}

			// Add the new method to the interface.
			interfaceType.Methods.List = append(interfaceType.Methods.List, newMethod)
			return
		}
	}
}

func addMethodToStruct(file *ast.File, layer string, rf RESTFactory) {
	kind, version := rf.GetR().SingularName, rf.GetProj().M.APIVersion
	recv := "b"
	retType := fmt.Sprintf("%s%s.%sBiz", strings.ToLower(kind), version, kind)
	body := fmt.Sprintf("%s%s.New(b.store)", strings.ToLower(kind), version)
	if len(rf.GetClients()) > 0 {
		body = fmt.Sprintf("%s%s.New(b.store, b.clientset)", strings.ToLower(kind), version)
	}
	methodName := fmt.Sprintf("%s%s", kind, strings.ToUpper(version))
	structName := "biz"
	if layer == "store" {
		recv = "store"
		retType = fmt.Sprintf("%sStore", kind)
		body = fmt.Sprintf("new%sStore(store)", kind)
		structName = "store"
		methodName = kind
	}

	// Check whether the struct exists.
	var targetStructExists bool
	var methodExists bool

	// First check whether the struct exists.
	ast.Inspect(file, func(n ast.Node) bool {
		if typeSpec, ok := n.(*ast.TypeSpec); ok {
			if _, ok := typeSpec.Type.(*ast.StructType); ok && typeSpec.Name.Name == structName {
				targetStructExists = true
				return false
			}
		}
		return true
	})

	if !targetStructExists {
		return
	}

	// Check whether a method with the same name exists.
	ast.Inspect(file, func(n ast.Node) bool {
		if funcDecl, ok := n.(*ast.FuncDecl); ok {
			// Check whether it is a method (has a receiver).
			if funcDecl.Recv != nil && len(funcDecl.Recv.List) > 0 {
				// Get the receiver type.
				recv := funcDecl.Recv.List[0].Type
				var recvName string

				// Handle pointer receivers.
				if starExpr, ok := recv.(*ast.StarExpr); ok {
					if ident, ok := starExpr.X.(*ast.Ident); ok {
						recvName = ident.Name
					}
				} else if ident, ok := recv.(*ast.Ident); ok {
					recvName = ident.Name
				}

				// Check the receiver type and method name.
				if recvName == structName && funcDecl.Name.Name == methodName {
					methodExists = true
					return false
				}
			}
		}
		return true
	})

	if methodExists {
		return
	}

	// Create a new method declaration.
	newMethod := &ast.FuncDecl{
		Doc: &ast.CommentGroup{
			List: []*ast.Comment{
				{
					Text:  fmt.Sprintf("// %s returns a %s.", methodName, retType),
					Slash: token.Pos(1),
				},
			},
		},
		Recv: &ast.FieldList{
			List: []*ast.Field{
				{
					Names: []*ast.Ident{
						{
							Name: recv,
						},
					},
					Type: &ast.StarExpr{
						X: ast.NewIdent(structName),
					},
				},
			},
		},
		Name: ast.NewIdent(methodName),
		Type: &ast.FuncType{
			/*
				Params: &ast.FieldList{
					List: []*ast.Field{
						{
							Names: []*ast.Ident{
								{
									Name: "password",
								},
							},
							Type: ast.NewIdent("string"),
						},
					},
				},
			*/
			Results: &ast.FieldList{
				List: []*ast.Field{
					{
						Type: ast.NewIdent(retType),
					},
				},
			},
		},
		Body: &ast.BlockStmt{
			List: []ast.Stmt{
				&ast.ReturnStmt{
					Results: []ast.Expr{
						&ast.Ident{Name: body},
					},
				},
			},
		},
	}

	// Add the new method to the file's declaration list.
	file.Decls = append(file.Decls, newMethod)
}

// Core logic for adding an import.
func addImport(f *ast.File, path string, packageName string) bool {
	// Skip if the import already exists.
	if hasImport(f, packageName) {
		return false
	}

	// Build the new import spec.
	newSpec := &ast.ImportSpec{
		Path: &ast.BasicLit{
			Kind:  token.STRING,
			Value: path,
		},
	}

	// Reuse addImportToAST for the shared "find/create the import block and append" logic.
	addImportToAST(f, newSpec)
	return true
}

// Check whether the specified import exists.
func hasImport(f *ast.File, packageName string) bool {
	hasImport := false
	for _, imp := range f.Imports {
		if strings.Contains(imp.Path.Value, packageName) {
			hasImport = true
			break
		}
	}

	return hasImport
}

func (fm *FileManager) AddImportToFile(filePath string, aliasName, importPath string) error {
	// 1. Read and parse the file.
	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, filePath, nil, parser.ParseComments)
	if err != nil {
		return fmt.Errorf("解析文件失败: %w", err)
	}

	// 2. Check whether the import already exists.
	for _, imp := range node.Imports {
		if imp.Path.Value == strconv.Quote(importPath) {
			return nil
		}
	}

	// 3. Build the new import node.
	newImport := &ast.ImportSpec{
		Name: &ast.Ident{Name: aliasName},
		Path: &ast.BasicLit{
			Kind:  token.STRING,
			Value: strconv.Quote(importPath),
		},
	}

	// 4. Add the new import to the AST (assuming addImportToAST is defined).
	addImportToAST(node, newImport)

	// 5. Convert the AST to a byte stream (using the go/format standard library).
	var buf bytes.Buffer
	if err := printer.Fprint(&buf, fset, node); err != nil {
		return err
	}

	formatted, err := format.Source(buf.Bytes())
	if err != nil {
		return err
	}

	if err := os.WriteFile(filePath, formatted, 0o644); err != nil {
		return err
	}

	fm.Print(Updated, filePath)
	return nil
}

// addImportToAST is a helper that adds an ImportSpec to the file's declaration list.
func addImportToAST(file *ast.File, newImp *ast.ImportSpec) {
	// Find an existing import declaration block.
	var importDecl *ast.GenDecl

	// Iterate over all top-level declarations.
	for _, decl := range file.Decls {
		if genDecl, ok := decl.(*ast.GenDecl); ok && genDecl.Tok == token.IMPORT {
			importDecl = genDecl
			// Finding the first import block is usually enough (a single import block is recommended).
			break
		}
	}

	if importDecl != nil {
		// Case A: an import (...) block already exists, append to it.
		// For readability, it is usually appended last.
		importDecl.Specs = append(importDecl.Specs, newImp)
	} else {
		// Case B: the file has no import block, create a new one.
		newDecl := &ast.GenDecl{
			Tok:    token.IMPORT,
			Lparen: token.NoPos, // To force the multi-line parenthesised form, set this to a non-zero value, but format.Node usually handles it automatically.
			Specs:  []ast.Spec{newImp},
		}

		// Insert the new import declaration after the package declaration.
		// The package is usually first, so we can insert the import at the front of Decls.
		// (If other const/var declarations came first, the logic might need to be more complex, but usually the import follows the package.)
		newDecls := make([]ast.Decl, 0, len(file.Decls)+1)
		newDecls = append(newDecls, newDecl)
		newDecls = append(newDecls, file.Decls...)
		file.Decls = newDecls
	}
}
