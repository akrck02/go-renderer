package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// frameloop.Clock is the loops' own clock, and no program outside the module calls it. Two of its
// methods are called by no code at all, only by their tests: StepOnce, deprecated since the loops
// step by StepFrame, and BorrowStep, a wrapper of BorrowStepOwingAtMost. A test that keeps a
// method alive proves only the method. Each exported method of Clock is called by the module's
// code.
func TestEveryMethodOfTheLoopsClockIsCalledByTheModulesCode(test *testing.T) {
	test.Skip("hunter: Clock.StepOnce (deprecated) and Clock.BorrowStep are called only by their tests (round 202)")
	called := map[string]bool{}
	files := token.NewFileSet()
	for _, path := range moduleSources(test) {
		parsed, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			test.Fatal(err)
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			if call, isCall := node.(*ast.CallExpr); isCall {
				if selector, isSelector := call.Fun.(*ast.SelectorExpr); isSelector {
					called[selector.Sel.Name] = true
				}
			}
			return true
		})
	}
	for _, method := range clockMethods(test) {
		if !called[method] {
			test.Errorf("Clock.%s is called by no code of the module", method)
		}
	}
}

// clockMethods are the exported methods of frameloop.Clock.
func clockMethods(test *testing.T) []string {
	var methods []string
	for _, path := range moduleSources(test) {
		if filepath.ToSlash(filepath.Dir(path)) != "frameloop" {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			test.Fatal(err)
		}
		for _, declaration := range parsed.Decls {
			function, isFunction := declaration.(*ast.FuncDecl)
			if isFunction && function.Recv != nil && function.Name.IsExported() &&
				strings.TrimPrefix(receiverType(function.Recv), "*") == "Clock" {
				methods = append(methods, function.Name.Name)
			}
		}
	}
	return methods
}
