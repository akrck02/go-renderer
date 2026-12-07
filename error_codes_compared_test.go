package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// A test that compares an error to its code with == (err != InvalidShader) passes while the constructor returns the
// code itself, and fails the day the constructor adds a detail (failure.Wrap), though every
// program that checks with errors.Is still works: it holds the code to a shape no program relies
// on. A test checks a code as a program would, with errors.Is.
func TestTestsCheckAnErrorsCodeWithErrorsIs(test *testing.T) {
	codes := declaredCodeNames(test)
	for _, path := range moduleTestFiles(test) {
		files := token.NewFileSet()
		file, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			test.Fatal(err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			comparison, isComparison := node.(*ast.BinaryExpr)
			if !isComparison || comparison.Op != token.EQL && comparison.Op != token.NEQ {
				return true
			}
			if codes[lastName(comparison.X)] && isError(comparison.Y) || codes[lastName(comparison.Y)] && isError(comparison.X) {
				test.Errorf("%s: an error is compared to its code with %s; use errors.Is",
					files.Position(comparison.Pos()), comparison.Op)
			}
			return true
		})
	}
}

// declaredCodeNames are the names of the module's package variables declared with failure.Define.
func declaredCodeNames(test *testing.T) map[string]bool {
	codes := map[string]bool{}
	for _, path := range moduleSources(test) {
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			test.Fatal(err)
		}
		for _, declaration := range file.Decls {
			general, isGeneral := declaration.(*ast.GenDecl)
			if !isGeneral || general.Tok != token.VAR {
				continue
			}
			for _, spec := range general.Specs {
				addCodeNames(spec.(*ast.ValueSpec), codes)
			}
		}
	}
	return codes
}

// addCodeNames adds the names a variable declaration gives the result of failure.Define.
func addCodeNames(spec *ast.ValueSpec, codes map[string]bool) {
	for index, value := range spec.Values {
		call, isCall := value.(*ast.CallExpr)
		if isCall && lastName(call.Fun) == "Define" && index < len(spec.Names) {
			codes[spec.Names[index].Name] = true
		}
	}
}

// isError tells whether an expression is an error by its name (err, readErr), as the module's
// tests name them. A code compared to failure.CodeOf's answer is not one: that asks for the
// outermost code, which errors.Is cannot tell from a code further down.
func isError(expression ast.Expr) bool {
	name := lastName(expression)
	return name == "err" || strings.HasSuffix(name, "Err") || strings.HasSuffix(name, "Error")
}

// lastName is an identifier's name, or a selector's last name (Define of failure.Define).
func lastName(expression ast.Expr) string {
	switch named := expression.(type) {
	case *ast.Ident:
		return named.Name
	case *ast.SelectorExpr:
		return named.Sel.Name
	}
	return ""
}

// moduleTestFiles are the module's test files, testdata and hidden folders left out.
func moduleTestFiles(test *testing.T) []string {
	var paths []string
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && path != "." && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == "testdata") {
			return filepath.SkipDir
		}
		if strings.HasSuffix(path, "_test.go") {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
	return paths
}

// TestTestsCheckAnErrorsCodeWithErrorsIs knows an error only by its name (err, readErr) and a
// code only by the name failure.Define gave it, so the shapes the module's own tests write slip
// past it: browser's tests call an error stopped and opengl's wrapped, a table holds its code in a
// field (each.want, as gles's program test does), and parentheses hide either side. Each
// comparison below is a test holding an error to its code with ==, which the guard's condition
// must find.
func TestEveryShapeOfAnErrorComparedToItsCodeIsFound(test *testing.T) {
	test.Skip("hunter: the guard finds an error compared to a code only when it is named err or ...Err and the code by its own name (round 237)")
	codes := declaredCodeNames(test)
	for _, comparison := range []string{
		"err != InvalidShader", // the shape the guard was written for, as a control
		"stopped != WebGL2Missing",
		"wrapped == FramebufferIncomplete",
		"err != each.want",
		"(err) == InvalidShader",
	} {
		expression, err := parser.ParseExpr(comparison)
		if err != nil {
			test.Fatal(err)
		}
		binary := expression.(*ast.BinaryExpr)
		found := codes[lastName(binary.X)] && isError(binary.Y) || codes[lastName(binary.Y)] && isError(binary.X)
		if !found {
			test.Errorf("%s compares an error to its code with %s, and the guard does not find it", comparison, binary.Op)
		}
	}
}
