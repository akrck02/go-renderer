package gles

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

// usesOfUnlimited counts the places in the module's code, tests left out, that read Unlimited: as
// gles.Unlimited from another package, or as Unlimited in this one, its declaration left out.
func usesOfUnlimited(test *testing.T) int {
	test.Helper()
	uses := 0
	files := token.NewFileSet()
	err := filepath.WalkDir(moduleRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && path != moduleRoot && (entry.Name() == "testdata" || strings.HasPrefix(entry.Name(), ".")) {
			return filepath.SkipDir
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		parsed, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil // a file this machine cannot parse reads nothing we count
		}
		inGles := filepath.Dir(path) == filepath.Join(moduleRoot, "gles")
		ast.Inspect(parsed, func(node ast.Node) bool {
			switch named := node.(type) {
			case *ast.ValueSpec:
				return !inGles || len(named.Names) != 1 || named.Names[0].Name != "Unlimited" // its declaration
			case *ast.SelectorExpr:
				if prefix, isName := named.X.(*ast.Ident); isName && prefix.Name == "gles" && named.Sel.Name == "Unlimited" {
					uses++
				}
			case *ast.Ident:
				if inGles && named.Name == "Unlimited" {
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

// Unlimited's comment says it is what a backend answers until it asks its device; an exported
// name belongs to the API only when a program, or another package, reads it. The desktop, the
// browser and Android each answer their own Limits, and nothing in the module or the stack reads
// Unlimited but this package's tests: a test's helper published as API.
func TestUnlimitedIsReadOutsideTheTests(test *testing.T) {
	test.Skip("hunter: gles.Unlimited is read only by gles's tests (nothing in the module or ~/projects/dev-*), though its comment says backends answer it: a test helper exported as API (severity 1, pre-existing)")
	if uses := usesOfUnlimited(test); uses == 0 {
		test.Error("only tests read gles.Unlimited: it is exported for them")
	}
}
