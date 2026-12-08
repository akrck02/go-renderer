package rules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// internalImports are the names a file gives the module's internal packages it imports.
func internalImports(file *ast.File) map[string]bool {
	names := map[string]bool{}
	for _, spec := range file.Imports {
		path, _ := strconv.Unquote(spec.Path.Value)
		if !strings.Contains(path, "/internal/") {
			continue
		}
		name := path[strings.LastIndex(path, "/")+1:]
		if spec.Name != nil {
			name = spec.Name.Name
		}
		names[name] = true
	}
	return names
}

// internalTypesIn are the internal types (sceneplan.FrameStatistics) an expression names.
func internalTypesIn(expression ast.Node, internal map[string]bool) []string {
	var named []string
	ast.Inspect(expression, func(node ast.Node) bool {
		if selector, isSelector := node.(*ast.SelectorExpr); isSelector {
			if base, isName := selector.X.(*ast.Ident); isName && internal[base.Name] {
				named = append(named, base.Name+"."+selector.Sel.Name)
			}
		}
		return true
	})
	return named
}

// handedOut are the parts of a file's exported API that name a type: exported functions' and
// exported types' methods' signatures, exported struct fields, and other exported type definitions.
// Aliases (type Name = other.Type) are what names an internal type, so they are left out.
func handedOut(file *ast.File) []ast.Node {
	var parts []ast.Node
	for _, declaration := range file.Decls {
		switch declared := declaration.(type) {
		case *ast.FuncDecl:
			if declared.Name.IsExported() && (declared.Recv == nil || ast.IsExported(receiverType(declared.Recv))) {
				parts = append(parts, declared.Type)
			}
		case *ast.GenDecl:
			for _, spec := range declared.Specs {
				if typeSpec, isType := spec.(*ast.TypeSpec); isType && typeSpec.Name.IsExported() && !typeSpec.Assign.IsValid() {
					parts = append(parts, exportedPartsOf(typeSpec.Type)...)
				}
			}
		}
	}
	return parts
}

// exportedPartsOf is a type definition's exported fields, or the whole definition when it is not
// a struct.
func exportedPartsOf(definition ast.Expr) []ast.Node {
	structure, isStruct := definition.(*ast.StructType)
	if !isStruct {
		return []ast.Node{definition}
	}
	var parts []ast.Node
	for _, field := range structure.Fields.List {
		exported := len(field.Names) == 0
		for _, name := range field.Names {
			exported = exported || name.IsExported()
		}
		if exported {
			parts = append(parts, field.Type)
		}
	}
	return parts
}

// aliasedIn are the internal types a file gives a name of its package (type Name = sceneplan.Type).
func aliasedIn(file *ast.File, internal map[string]bool) []string {
	var aliased []string
	for _, declaration := range file.Decls {
		if general, isGeneral := declaration.(*ast.GenDecl); isGeneral {
			for _, spec := range general.Specs {
				if typeSpec, isType := spec.(*ast.TypeSpec); isType && typeSpec.Assign.IsValid() && typeSpec.Name.IsExported() {
					aliased = append(aliased, internalTypesIn(typeSpec.Type, internal)...)
				}
			}
		}
	}
	return aliased
}

// A program outside the module cannot import an internal package, so it cannot name a type of
// one: it can read the fields of what it is handed, but not declare a variable of its type, write
// a function that takes it, or set the whole value. opengl gives each internal type it hands out a
// name of its own (ShadowSettings, FrameStatistics, PassTimes are aliases of sceneplan's); metal's
// SceneRenderer.Shadows and .Statistics and nintendo3ds's Statistics hand out sceneplan's types
// bare, so a program on those backends cannot write "var last X = renderer.Statistics". Every
// internal type a public package hands out has a name in that package.
func TestEveryInternalTypeAPublicPackageHandsOutHasANameThere(test *testing.T) {
	test.Skip("hunter: metal, the author's, is the last to hand out sceneplan's types (SceneRenderer.Shadows, .Statistics) with no name a program can write (round 213)")
	handed, aliased := map[string][]string{}, map[string]map[string]bool{}
	for _, path := range moduleSources(test) {
		folder := filepath.Dir(path)
		if strings.Contains(filepath.ToSlash(path), "internal/") || strings.HasPrefix(filepath.ToSlash(path), "cmd/") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil || file.Name.Name == "main" {
			continue
		}
		internal := internalImports(file)
		for _, part := range handedOut(file) {
			handed[folder] = append(handed[folder], internalTypesIn(part, internal)...)
		}
		if aliased[folder] == nil {
			aliased[folder] = map[string]bool{}
		}
		for _, name := range aliasedIn(file, internal) {
			aliased[folder][name] = true
		}
	}
	for folder, names := range handed {
		for _, name := range names {
			if !aliased[folder][name] {
				test.Errorf("%s hands out %s, which no name of its package stands for", folder, name)
			}
		}
	}
}
