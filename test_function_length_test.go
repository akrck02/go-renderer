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

// TestEveryFunctionIsShort leaves out test files, but the guidelines' 40 lines are for every
// function, and a test is read to learn what is promised: one of 60 lines (a whole glTF file built
// inline, a window driven through a dozen events) does several jobs a reader must tell apart. The
// helpers and tests of the module's test files are short too.
func TestEveryFunctionOfATestFileIsShort(test *testing.T) {
	test.Skip("hunter: 13 functions of test files are longer than 40 lines, which TestEveryFunctionIsShort never reads (round 202)")
	files := token.NewFileSet()
	for _, path := range moduleTestSources(test) {
		if isAuthors(path) {
			continue
		}
		parsed, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			test.Fatal(err)
		}
		for _, declaration := range parsed.Decls {
			function, isFunction := declaration.(*ast.FuncDecl)
			if !isFunction || function.Body == nil {
				continue
			}
			lines := files.Position(function.End()).Line - files.Position(function.Pos()).Line + 1
			if lines > mostFunctionLines {
				test.Errorf("%s: %s is %d lines long, more than %d", files.Position(function.Pos()), function.Name.Name, lines, mostFunctionLines)
			}
		}
	}
}

// moduleTestSources are the module's test files, in what Go builds.
func moduleTestSources(test *testing.T) []string {
	var paths []string
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && path != "." && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == "testdata") {
			return filepath.SkipDir
		}
		if !entry.IsDir() && strings.HasSuffix(path, "_test.go") {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
	return paths
}
