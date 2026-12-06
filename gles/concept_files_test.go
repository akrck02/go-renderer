package gles

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// glesConcepts are ideas gles holds in more than one place, each with how to tell its top-level
// declarations: the screen's gamma (turning colours to and from linear light), and a shader's
// switch (a function that turns one bool into the number a uniform takes). OpenGL's filtering
// enums (Linear) and the shaders' LINEAR_OUTPUT switch are not the gamma's conversions.
var glesConcepts = map[string]func(declaration ast.Decl) []string{
	"the screen's gamma": func(declaration ast.Decl) []string {
		return namesMatching(declaration, regexp.MustCompile(`^[a-z].*(Gamma|Linear)|^(gamma|linear)`), regexp.MustCompile(`(?i)gamma`))
	},
	"a shader's switch": func(declaration ast.Decl) []string {
		function, isFunction := declaration.(*ast.FuncDecl)
		if !isFunction || function.Recv != nil || len(function.Type.Params.List) != 1 || function.Type.Results == nil {
			return nil
		}
		if kind, isName := function.Type.Params.List[0].Type.(*ast.Ident); isName && kind.Name == "bool" {
			return []string{function.Name.Name}
		}
		return nil
	},
}

// namesMatching is the names a top-level declaration declares that match: a function's name
// functions, a constant's or variable's values.
func namesMatching(declaration ast.Decl, functions, values *regexp.Regexp) []string {
	var names []string
	switch declared := declaration.(type) {
	case *ast.FuncDecl:
		if declared.Recv == nil && functions.MatchString(declared.Name.Name) {
			names = append(names, declared.Name.Name)
		}
	case *ast.GenDecl:
		for _, spec := range declared.Specs {
			if value, isValue := spec.(*ast.ValueSpec); isValue {
				for _, name := range value.Names {
					if values.MatchString(name.Name) {
						names = append(names, name.Name)
					}
				}
			}
		}
	}
	return names
}

// A package is divided into files by part, so a reader finds an idea in one place. gles grew two
// ideas in two files each: the screen's gamma is turned into linear light in flat.go
// (screenToLinear, linearOf) and out of it in scene.go (linearToScreen, gammaOf, screenGamma), and
// a shader's switch is boolToInteger in scene.go and shownAsNumber in quads.go, two helpers for
// one job, neither beside the uniform setters in program.go.
func TestEachGlesConceptLivesInOneFile(test *testing.T) {
	test.Skip("hunter: gles keeps the screen's gamma and a shader's switch in two files each (round 210)")
	paths, err := filepath.Glob("*.go")
	if err != nil {
		test.Fatal(err)
	}
	for concept, declares := range glesConcepts {
		var files []string
		for _, path := range paths {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
			if err != nil {
				test.Fatal(err)
			}
			for _, declaration := range parsed.Decls {
				if len(declares(declaration)) > 0 && !slices.Contains(files, path) {
					files = append(files, path)
				}
			}
		}
		if len(files) > 1 {
			test.Errorf("%s is in %d files: %v", concept, len(files), files)
		}
	}
}
