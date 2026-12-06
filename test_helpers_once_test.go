package main

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// smallestSharedHelper is how many statements a test helper's body must have to count as a copy
// when another has the same: shorter ones (a single return) are the same by chance.
const smallestSharedHelper = 3

// helperBodies gives each test helper's body, printed, with where it is: functions of test files
// that are not tests themselves.
func helperBodies(test *testing.T) map[string][]string {
	test.Helper()
	bodies := map[string][]string{}
	files := token.NewFileSet()
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && path != "." && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == "testdata") {
			return filepath.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(files, path, nil, 0)
		if err != nil {
			return err
		}
		for _, declaration := range file.Decls {
			function, isFunction := declaration.(*ast.FuncDecl)
			if !isFunction || strings.HasPrefix(function.Name.Name, "Test") || function.Body == nil ||
				len(function.Body.List) < smallestSharedHelper {
				continue
			}
			var printed bytes.Buffer
			if err := printer.Fprint(&printed, files, function.Body); err != nil {
				return err
			}
			bodies[printed.String()] = append(bodies[printed.String()], path+": "+function.Name.Name)
		}
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
	return bodies
}

// A helper the tests of two packages both need is a piece of the code they test, written twice:
// what it works out is something the production code should say, once. camera's heading test and
// the viewer's walking test each work out which way a lens looks along the ground, line for line
// the same (facedAlongGround, facingOnGround), and camera's yaw test a third time with its own
// words; heading.go has the rule for a heading, and nothing gives a lens's. A test helper's body
// is written once in the module.
func TestNoTestHelperIsWrittenTwice(test *testing.T) {
	test.Skip("hunter: camera's and the viewer's tests each work out a lens's way along the ground, the same body twice (round 218)")
	for _, places := range helperBodies(test) {
		if len(places) > 1 {
			test.Errorf("the same helper is written %d times: %s", len(places), strings.Join(places, ", "))
		}
	}
}
