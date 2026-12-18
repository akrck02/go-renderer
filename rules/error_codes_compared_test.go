package rules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A test that compares an error to its code with == (err != InvalidShader) passes while the
// constructor returns the code itself, and fails the day the constructor adds a detail
// (failure.Wrap), though every program that checks with errors.Is still works: it holds the code
// to a shape no program relies on. A test checks a code as a program would, with errors.Is.
func TestTestsCheckAnErrorsCodeWithErrorsIs(test *testing.T) {
	codes := declaredCodeNames(test)
	for _, path := range moduleTestFiles(test) {
		files := token.NewFileSet()
		file, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			test.Fatal(err)
		}
		for _, position := range codeComparisons(file, codes) {
			test.Errorf("%s: an error is compared to its code with == or a switch; use errors.Is",
				files.Position(position))
		}
	}
}

// codeComparisons are the places a file compares a value to a code with == or !=, or switches on
// one with a code among its cases. The code side is what is recognised, whatever the error is
// called: a value failure.Define made, a struct field the file declares as an error or a
// *failure.Code (a table's each.want), or a variable or parameter of the function so declared. A
// code compared to failure.CodeOf's answer is left alone: that asks for the outermost code, which
// errors.Is cannot tell from one further down.
func codeComparisons(file *ast.File, codes map[string]bool) []token.Pos {
	fields, outermost := codeFields(file), outermostCodes(file)
	var found []token.Pos
	for _, declaration := range file.Decls {
		function, isFunction := declaration.(*ast.FuncDecl)
		if !isFunction || function.Body == nil {
			continue
		}
		locals := codeLocals(function)
		isCode := func(expression ast.Expr) bool {
			if selector, isSelector := ast.Unparen(expression).(*ast.SelectorExpr); isSelector && fields[selector.Sel.Name] {
				return true
			}
			return codes[lastName(expression)] || locals[lastName(expression)]
		}
		found = append(found, comparisonsIn(function.Body, isCode, outermost)...)
	}
	return found
}

// comparisonsIn are a function body's comparisons and switches of a value against a code.
func comparisonsIn(body *ast.BlockStmt, isCode func(ast.Expr) bool, outermost map[string]bool) []token.Pos {
	var found []token.Pos
	ast.Inspect(body, func(node ast.Node) bool {
		switch compared := node.(type) {
		case *ast.BinaryExpr:
			if compared.Op != token.EQL && compared.Op != token.NEQ || isNil(compared.X) || isNil(compared.Y) {
				return true
			}
			if (isCode(compared.X) || isCode(compared.Y)) && !outermost[lastName(compared.X)] && !outermost[lastName(compared.Y)] {
				found = append(found, compared.Pos())
			}
		case *ast.SwitchStmt:
			if compared.Tag != nil && !outermost[lastName(compared.Tag)] && switchesOnACode(compared, isCode) {
				found = append(found, compared.Pos())
			}
		}
		return true
	})
	return found
}

// switchesOnACode tells whether one of a switch's cases is a code.
func switchesOnACode(statement *ast.SwitchStmt, isCode func(ast.Expr) bool) bool {
	for _, clause := range statement.Body.List {
		if slices.ContainsFunc(clause.(*ast.CaseClause).List, isCode) {
			return true
		}
	}
	return false
}

// codeFields are the names of the struct fields a file declares as an error or a *failure.Code.
func codeFields(file *ast.File) map[string]bool {
	fields := map[string]bool{}
	ast.Inspect(file, func(node ast.Node) bool {
		if structure, isStruct := node.(*ast.StructType); isStruct {
			for _, field := range structure.Fields.List {
				addCodeNamesOfType(field.Names, field.Type, fields)
			}
		}
		return true
	})
	return fields
}

// codeLocals are the parameters and variables a function declares as an error or a *failure.Code.
func codeLocals(function *ast.FuncDecl) map[string]bool {
	locals := map[string]bool{}
	for _, parameter := range function.Type.Params.List {
		addCodeNamesOfType(parameter.Names, parameter.Type, locals)
	}
	ast.Inspect(function.Body, func(node ast.Node) bool {
		if spec, isSpec := node.(*ast.ValueSpec); isSpec && spec.Type != nil {
			addCodeNamesOfType(spec.Names, spec.Type, locals)
		}
		return true
	})
	return locals
}

// addCodeNamesOfType adds the names when their type is error or *failure.Code.
func addCodeNamesOfType(names []*ast.Ident, kind ast.Expr, holders map[string]bool) {
	if !holdsACode(kind) {
		return
	}
	for _, name := range names {
		holders[name.Name] = true
	}
}

// holdsACode tells whether a type is error or *failure.Code.
func holdsACode(kind ast.Expr) bool {
	if identifier, isIdentifier := kind.(*ast.Ident); isIdentifier {
		return identifier.Name == "error"
	}
	pointer, isPointer := kind.(*ast.StarExpr)
	return isPointer && lastName(pointer.X) == "Code"
}

// outermostCodes are the names a file gives failure.CodeOf's answers (code := failure.CodeOf(err)),
// with CodeOf itself, for a comparison written with the call inline.
func outermostCodes(file *ast.File) map[string]bool {
	names := map[string]bool{"CodeOf": true}
	ast.Inspect(file, func(node ast.Node) bool {
		assignment, isAssignment := node.(*ast.AssignStmt)
		if isAssignment && len(assignment.Rhs) == 1 && lastName(assignment.Rhs[0]) == "CodeOf" {
			for _, name := range assignment.Lhs {
				names[lastName(name)] = true
			}
		}
		return true
	})
	return names
}

// isNil tells whether an expression is nil.
func isNil(expression ast.Expr) bool { return lastName(expression) == "nil" }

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

// lastName is an identifier's name, a selector's last name (Define of failure.Define), what a
// pair of parentheses holds, or the name of the function a call calls.
func lastName(expression ast.Expr) string {
	switch named := expression.(type) {
	case *ast.ParenExpr:
		return lastName(named.X)
	case *ast.CallExpr:
		return lastName(named.Fun)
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

// The guard once knew an error only by its name (err, readErr) and a code only by the name
// failure.Define gave it, so the shapes the module's own tests write slipped past it: browser's
// tests call an error stopped and opengl's wrapped, a table holds its code in a field (each.want,
// as gles's program test does), parentheses hide either side, and a switch compares too. Each
// comparison below holds an error to its code with ==, and the guard finds every one; the last
// asks for the outermost code, which is what CodeOf is for, and is left alone.
func TestEveryShapeOfAnErrorComparedToItsCodeIsFound(test *testing.T) {
	const source = `package sample

func shapes(err, stopped, wrapped error, each struct{ want error }) {
	_ = err != InvalidShader
	_ = stopped != WebGL2Missing
	_ = wrapped == FramebufferIncomplete
	_ = err != each.want
	_ = (err) == InvalidShader
	switch err {
	case InvalidShader:
	}
	_ = failure.CodeOf(err) != InvalidShader
}
`
	file, err := parser.ParseFile(token.NewFileSet(), "sample_test.go", source, parser.SkipObjectResolution)
	if err != nil {
		test.Fatal(err)
	}
	const comparisons = 6
	if found := codeComparisons(file, declaredCodeNames(test)); len(found) != comparisons {
		test.Errorf("the guard finds %d of the %d comparisons of an error to its code", len(found), comparisons)
	}
}
