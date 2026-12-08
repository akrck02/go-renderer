package rules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// codedPackages are the folders, with what is under them, whose errors all carry a code: made with
// failure.Define in each package's errors.go, never with errors.New or fmt.Errorf, so a program can
// tell them apart by code and not by text.
var codedPackages = []string{"opengl", "gles", "windowloop", "window", "frameloop", "overlay/internal/colourfont", "overlay/internal/fontfiles"}

// Every error the drawing packages make carries a code. A tool run by hand (a file built only with
// the ignore tag, such as overlay's font cutter) is no part of the packages and is left out.
func TestEveryErrorOfTheDrawingPackagesCarriesACode(test *testing.T) {
	files := token.NewFileSet()
	for _, folder := range codedPackages {
		err := filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			source, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if strings.HasPrefix(string(source), "//go:build ignore") {
				return nil
			}
			parsed, err := parser.ParseFile(files, path, source, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			for _, maker := range uncodedErrorsIn(parsed) {
				test.Errorf("%s makes an error with %s.%s: declare a code in its package's errors.go",
					files.Position(maker.Pos()), maker.X.(*ast.Ident).Name, maker.Sel.Name)
			}
			return nil
		})
		if err != nil {
			test.Fatal(err)
		}
	}
}

// uncodedErrorsIn are a file's calls to errors.New and fmt.Errorf.
func uncodedErrorsIn(file *ast.File) []*ast.SelectorExpr {
	var found []*ast.SelectorExpr
	ast.Inspect(file, func(node ast.Node) bool {
		call, isCall := node.(*ast.CallExpr)
		if !isCall {
			return true
		}
		selector, isSelector := call.Fun.(*ast.SelectorExpr)
		if !isSelector {
			return true
		}
		if prefix, isName := selector.X.(*ast.Ident); isName &&
			(prefix.Name == "errors" && selector.Sel.Name == "New" || prefix.Name == "fmt" && selector.Sel.Name == "Errorf") {
			found = append(found, selector)
		}
		return true
	})
	return found
}
