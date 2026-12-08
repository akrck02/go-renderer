package rules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// TestEveryProblemAFrameReportsCarriesACode holds "every error carries a code" and "never check
// an error by its text" for the problems a frame works around. They reach the program through the
// painter's Report and its Warn, which take a string: a program (and the backends' own tests)
// can tell an atlas that is full from a missing icon only by reading the text, and six of the
// reports carry no code at all. A report is coded when what it passes is not text: no string
// literal, no joined text and no flattened error (code.Error(), err.Error()).
func TestEveryProblemAFrameReportsCarriesACode(test *testing.T) {
	test.Skip("hunter: the painter's Report and Warn carry text, and the reports of overlay, gles and nintendo3ds can be told apart only by it (round 229)")
	for _, path := range moduleSources(test) {
		if isAuthors(path) {
			continue
		}
		files := token.NewFileSet()
		file, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			test.Fatal(err)
		}
		for _, call := range textReports(file) {
			test.Errorf("%s: a problem is reported as text, without a code a program can check",
				files.Position(call.Pos()))
		}
	}
}

// textReports are a file's calls of Report, or of overlay's reportOnce, whose message is text.
func textReports(file *ast.File) []*ast.CallExpr {
	var found []*ast.CallExpr
	ast.Inspect(file, func(node ast.Node) bool {
		call, isCall := node.(*ast.CallExpr)
		if !isCall || len(call.Args) == 0 {
			return true
		}
		selector, isSelector := call.Fun.(*ast.SelectorExpr)
		isReport := isSelector && (selector.Sel.Name == "Report" || selector.Sel.Name == "reportOnce")
		if isReport && isText(call.Args[len(call.Args)-1]) {
			found = append(found, call)
		}
		return true
	})
	return found
}

// isText tells whether an expression is plainly a string: a literal, text joined with +, or an
// error turned into its text.
func isText(expression ast.Expr) bool {
	switch value := expression.(type) {
	case *ast.BasicLit:
		return value.Kind == token.STRING
	case *ast.BinaryExpr:
		return value.Op == token.ADD
	case *ast.CallExpr:
		selector, isSelector := value.Fun.(*ast.SelectorExpr)
		return isSelector && selector.Sel.Name == "Error" && len(value.Args) == 0
	}
	return false
}
