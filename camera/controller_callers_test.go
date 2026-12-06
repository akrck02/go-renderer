package camera

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// moduleRoot is the folder of go.mod, seen from this package's folder.
const moduleRoot = ".."

// usesOfController counts the places in the module's code, tests left out, that name the
// Controller contract: as camera.Controller from another package, or as Controller inside this
// one, its own declaration left out.
func usesOfController(test *testing.T) int {
	test.Helper()
	uses := 0
	files := token.NewFileSet()
	err := filepath.WalkDir(moduleRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && (entry.Name() == "testdata" || strings.HasPrefix(entry.Name(), ".")) && path != moduleRoot {
			return filepath.SkipDir
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		parsed, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil // a file for another platform's tags may not parse here; it names nothing we count
		}
		inCamera := parsed.Name.Name == "camera" && filepath.Dir(path) == filepath.Join(moduleRoot, "camera")
		ast.Inspect(parsed, func(node ast.Node) bool {
			switch named := node.(type) {
			case *ast.TypeSpec:
				if inCamera && named.Name.Name == "Controller" {
					return false // the declaration itself is no use
				}
			case *ast.SelectorExpr:
				if prefix, isName := named.X.(*ast.Ident); isName && prefix.Name == "camera" && named.Sel.Name == "Controller" {
					uses++
				}
			case *ast.Ident:
				if inCamera && named.Name == "Controller" {
					uses++
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
	return uses
}

// A contract is for its callers: a function or a field that takes any controller. Orbit, Walk and
// Map each move a camera, but nothing in the renderer (nor in the stack's programs, searched)
// takes a Controller, so the interface promises a choice no one makes and only grows the API.
func TestTheControllerContractHasACaller(test *testing.T) {
	test.Skip("hunter: camera.Controller is declared beside its three implementations (Orbit, Walk, Map) and nothing in the module or in ~/projects/dev-* takes one: a contract with no caller (severity 1, pre-existing)")
	if uses := usesOfController(test); uses == 0 {
		test.Error("nothing takes a camera.Controller: the contract has no caller")
	}
}
