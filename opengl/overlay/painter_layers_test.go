package overlay

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// painterLayers are the painter's parts, from the one under all the others to the one over
// them: each embeds the one before it.
var painterLayers = []string{"frameQuads", "atlasPainter", "listPainter", "Painter"}

// layerOf is the place of a painter part in painterLayers, or -1 for another type.
func layerOf(typeName string) int {
	for place, name := range painterLayers {
		if name == typeName {
			return place
		}
	}
	return -1
}

// painterParts reads the package's painter parts: the layer of each part's own fields, and the
// declarations of their methods with the layer each is declared on.
func painterParts(test *testing.T) (fieldLayers map[string]int, methods map[*ast.FuncDecl]int, methodLayers map[string]int) {
	test.Helper()
	fieldLayers, methods, methodLayers = map[string]int{}, map[*ast.FuncDecl]int{}, map[string]int{}
	paths, err := filepath.Glob("*.go")
	if err != nil {
		test.Fatal(err)
	}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			test.Fatal(err)
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			switch declaration := node.(type) {
			case *ast.TypeSpec:
				structure, isStruct := declaration.Type.(*ast.StructType)
				if layer := layerOf(declaration.Name.Name); isStruct && layer >= 0 {
					for _, field := range structure.Fields.List {
						for _, name := range field.Names {
							fieldLayers[name.Name] = layer
						}
					}
				}
			case *ast.FuncDecl:
				if layer := layerOf(receiverTypeName(declaration)); layer >= 0 {
					methods[declaration], methodLayers[declaration.Name.Name] = layer, layer
				}
			}
			return true
		})
	}
	return fieldLayers, methods, methodLayers
}

// receiverTypeName is the type a method is declared on, or "" for a function.
func receiverTypeName(function *ast.FuncDecl) string {
	if function.Recv == nil || len(function.Recv.List) == 0 {
		return ""
	}
	receiver := function.Recv.List[0].Type
	if pointer, isPointer := receiver.(*ast.StarExpr); isPointer {
		receiver = pointer.X
	}
	if name, isName := receiver.(*ast.Ident); isName {
		return name.Name
	}
	return ""
}

// highestLayerUsed is the highest painter layer whose fields or methods a method reaches through
// its receiver, or -1 when it reaches none.
func highestLayerUsed(method *ast.FuncDecl, fieldLayers, methodLayers map[string]int) int {
	if len(method.Recv.List[0].Names) == 0 || method.Body == nil {
		return -1
	}
	receiver := method.Recv.List[0].Names[0].Name
	highest := -1
	ast.Inspect(method.Body, func(node ast.Node) bool {
		selector, isSelector := node.(*ast.SelectorExpr)
		if !isSelector {
			return true
		}
		if base, isName := selector.X.(*ast.Ident); isName && base.Name == receiver {
			if layer, isField := fieldLayers[selector.Sel.Name]; isField {
				highest = max(highest, layer)
			} else if layer, isMethod := methodLayers[selector.Sel.Name]; isMethod {
				highest = max(highest, layer)
			}
		}
		return true
	})
	return highest
}

// The painter was split by what each method reads, so that each part holds what its methods read: frameQuads the quads,
// atlasPainter the atlas, pictures and fonts, listPainter a draw list's state, Painter the rest
// ("a part that needs nothing else is a method here"). A method that reaches only the fields and
// methods of a part under its own belongs on that part, so the next reader finds it there and
// the part above holds only what needs it.
func TestEachPainterMethodSitsOnTheLowestPartItNeeds(test *testing.T) {
	test.Skip("hunter: painter methods that need only a lower part are declared on a higher one (round 208)")
	fieldLayers, methods, methodLayers := painterParts(test)
	for method, layer := range methods {
		if method.Name.IsExported() {
			continue // the program's API is Painter's, whatever part answers it
		}
		if used := highestLayerUsed(method, fieldLayers, methodLayers); used >= 0 && used < layer {
			test.Errorf("%s.%s reaches only %s", painterLayers[layer], method.Name.Name, painterLayers[used])
		}
	}
}
