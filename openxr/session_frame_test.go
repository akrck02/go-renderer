package openxr

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"testing"
)

// cgoDirective is a #cgo noescape or nocallback line of a preamble, with the C function it names.
var cgoDirective = regexp.MustCompile(`#cgo (noescape|nocallback) (\w+)`)

// frameFunctions are the session's functions a program calls every frame from files with more in
// them than the frame: session_frame.go is read whole.
var frameFunctions = map[string]bool{"PollEvents": true, "acquirePanel": true}

// Every C call a frame makes with the address of an answer (&displayTime, &hands[0]) is declared
// noescape and nocallback: without both, cgo moves the answer to the heap, and a headset's frame
// allocates (ten times or more a frame before they were declared). The session's code builds only for
// Android, so this reads the source, on any computer.
func TestTheCallsOfEveryFrameKeepTheirAnswersOffTheHeap(test *testing.T) {
	files := token.NewFileSet()
	paths, err := filepath.Glob("session*.go")
	if err != nil {
		test.Fatal(err)
	}
	declared := map[string]bool{}
	var parsed []*ast.File
	for _, path := range paths {
		file, err := parser.ParseFile(files, path, nil, parser.ParseComments)
		if err != nil {
			test.Fatal(err)
		}
		for _, group := range file.Comments {
			for _, found := range cgoDirective.FindAllStringSubmatch(group.Text(), -1) {
				declared[found[1]+" "+found[2]] = true
			}
		}
		parsed = append(parsed, file)
	}
	for _, file := range parsed {
		isFrameFile := filepath.Base(files.Position(file.Pos()).Filename) == "session_frame.go"
		for _, call := range callsWithAddresses(file, isFrameFile) {
			if !declared["noescape "+call.name] || !declared["nocallback "+call.name] {
				test.Errorf("%s: C.%s is given an address every frame and is not declared noescape and nocallback",
					files.Position(call.position), call.name)
			}
		}
	}
}

// addressedCall is a call of a C function that is given an address.
type addressedCall struct {
	name     string
	position token.Pos
}

// callsWithAddresses are the C calls given an address in a file's frame functions: all of its
// functions when the whole file is the frame's.
func callsWithAddresses(file *ast.File, wholeFile bool) []addressedCall {
	var calls []addressedCall
	for _, declaration := range file.Decls {
		function, isFunction := declaration.(*ast.FuncDecl)
		if !isFunction || !wholeFile && !frameFunctions[function.Name.Name] {
			continue
		}
		ast.Inspect(function, func(node ast.Node) bool {
			call, isCall := node.(*ast.CallExpr)
			if !isCall {
				return true
			}
			selector, isSelector := call.Fun.(*ast.SelectorExpr)
			if !isSelector {
				return true
			}
			if prefix, isIdentifier := selector.X.(*ast.Ident); !isIdentifier || prefix.Name != "C" {
				return true
			}
			for _, argument := range call.Args {
				if unary, isUnary := argument.(*ast.UnaryExpr); isUnary && unary.Op == token.AND {
					calls = append(calls, addressedCall{selector.Sel.Name, call.Pos()})
					break
				}
			}
			return true
		})
	}
	return calls
}
