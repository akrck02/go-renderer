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
const moduleRoot = "../.."

// usesOfUnlimited tells whether the module's code, tests left out, declares gles.Unlimited, and
// counts the places that read it: as gles.Unlimited from another package, or as Unlimited in this
// one, its declaration left out.
func usesOfUnlimited(test *testing.T) (declared bool, uses int) {
	test.Helper()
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
		fileDeclares, fileUses := unlimitedIn(parsed, filepath.Dir(path) == filepath.Join(moduleRoot, "backend", "gles"))
		declared, uses = declared || fileDeclares, uses+fileUses
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
	return declared, uses
}

// unlimitedIn tells whether a parsed file declares Unlimited (only gles can: inGles), and counts
// its reads of it, the declaration left out.
func unlimitedIn(parsed *ast.File, inGles bool) (declared bool, uses int) {
	ast.Inspect(parsed, func(node ast.Node) bool {
		switch named := node.(type) {
		case *ast.ValueSpec:
			isDeclaration := inGles && len(named.Names) == 1 && named.Names[0].Name == "Unlimited"
			declared = declared || isDeclaration
			return !isDeclaration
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
	return declared, uses
}

// Unlimited's comment says it is what a backend answers until it asks its device; an exported
// name belongs to the API only when a program, or another package, reads it. The desktop, the
// browser and Android each answer their own Limits, and nothing in the module or the stack reads
// Unlimited but this package's tests: a test's helper published as API. It is now the tests' own
// (unlimited, in functions_test.go); were it exported again, something outside them must read it.
func TestUnlimitedIsReadOutsideTheTests(test *testing.T) {
	if declared, uses := usesOfUnlimited(test); declared && uses == 0 {
		test.Error("only tests read gles.Unlimited: it is exported for them")
	}
}
