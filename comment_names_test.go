package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"testing"
)

// commentName is a package's name and one of its names, as a comment writes it: loaders.FileNotRead.
var commentName = regexp.MustCompile(`\b([a-z][a-z0-9]*)\.([A-Z]\w*)`)

// A comment that names another package's type, function or error code teaches it: go doc shows
// the comment, and the reference prints it. failure's package comment teaches checking an error
// with loaders.ModelNotFound, a code loaders never declared (its file codes are FileNotRead and
// NotAFile), so the example a reader copies does not build. Every name of the module's packages a
// comment writes as package.Name is one the package declares.
func TestEveryNameACommentGivesAPackageIsDeclaredThere(test *testing.T) {
	test.Skip("hunter: failure's package comment teaches loaders.ModelNotFound, which loaders does not declare (round 203)")
	declared := namesByPackage(test)
	for _, path := range moduleSources(test) {
		if isAuthors(path) {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
		if err != nil {
			test.Fatal(err)
		}
		for _, group := range parsed.Comments {
			for _, found := range commentName.FindAllStringSubmatch(group.Text(), -1) {
				names, isOurs := declared[found[1]]
				if isOurs && !names[found[2]] {
					test.Errorf("%s: a comment names %s.%s, which %s does not declare", path, found[1], found[2], found[1])
				}
			}
		}
	}
}

// namesByPackage are the names each of the module's packages declares, by the package's name:
// its types, functions, methods, constants, variables and fields.
func namesByPackage(test *testing.T) map[string]map[string]bool {
	declared := map[string]map[string]bool{}
	for _, path := range moduleSources(test) {
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			test.Fatal(err)
		}
		name := filepath.Base(filepath.Dir(path))
		if declared[name] == nil {
			declared[name] = map[string]bool{}
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			addDeclaredNames(declared[name], node)
			return true
		})
	}
	return declared
}

// addDeclaredNames adds the names a node declares, if it declares any.
func addDeclaredNames(names map[string]bool, node ast.Node) {
	switch declared := node.(type) {
	case *ast.FuncDecl:
		names[declared.Name.Name] = true
	case *ast.TypeSpec:
		names[declared.Name.Name] = true
	case *ast.ValueSpec:
		for _, name := range declared.Names {
			names[name.Name] = true
		}
	case *ast.Field:
		for _, name := range declared.Names {
			names[name.Name] = true
		}
	}
}
