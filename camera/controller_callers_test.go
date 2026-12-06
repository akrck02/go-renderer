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
// one, its own declaration left out. declared tells whether camera declares it at all.
func usesOfController(test *testing.T) (uses int, declared bool) {
	test.Helper()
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
		fileUses, fileDeclares := controllerNames(parsed, inCamera)
		uses += fileUses
		declared = declared || fileDeclares
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
	return uses, declared
}

// controllerNames counts the names of the Controller contract in one parsed file: camera.Controller
// anywhere, and Controller alone inside the camera package, whose declaration it reports instead.
func controllerNames(parsed *ast.File, inCamera bool) (uses int, declared bool) {
	ast.Inspect(parsed, func(node ast.Node) bool {
		switch named := node.(type) {
		case *ast.TypeSpec:
			if inCamera && named.Name.Name == "Controller" {
				declared = true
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
	return uses, declared
}

// A contract is for its callers: a function or a field that takes any controller. Orbit, Walk and
// Map each move a camera, but nothing in the renderer (nor in the stack's programs, searched)
// took a Controller: the viewer moves each with its own near plane, so one caller would have been
// forced. The interface went; if it comes back, it comes back with what takes it.
func TestACameraControllerContractIsDeclaredOnlyWithACaller(test *testing.T) {
	if uses, declared := usesOfController(test); declared && uses == 0 {
		test.Error("nothing takes a camera.Controller: the contract has no caller")
	}
}
