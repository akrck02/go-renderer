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

// mostFunctionLines is how long a function may be, from its first line to its closing brace: one
// longer is usually doing two jobs, and splits into functions named for each.
const mostFunctionLines = 40

// authorsFolders and authorsFiles hold code the author wrote by hand, which these rules do not
// reshape.
var authorsFolders = []string{"immediate", "backend/software", "backend/vulkan", "backend/metal", "backend/webgpu"}

var authorsFiles = []string{"backend/opengl/opengl.go", "backend/opengl/renderer.go", "backend/opengl/window.go"}

// Every function of the module, programs included, does one job, so it fits on a screen and its
// name says what it does.
func TestEveryFunctionIsShort(test *testing.T) {
	files := token.NewFileSet()
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return skippedFolder(path, entry.Name())
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") ||
			slices.Contains(authorsFiles, filepath.ToSlash(path)) {
			return nil
		}
		parsed, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		for _, declaration := range parsed.Decls {
			function, isFunction := declaration.(*ast.FuncDecl)
			if !isFunction || function.Body == nil {
				continue
			}
			lines := files.Position(function.End()).Line - files.Position(function.Pos()).Line + 1
			if lines > mostFunctionLines {
				test.Errorf("%s: %s is %d lines long, more than %d: split it into functions named for each job",
					files.Position(function.Pos()), function.Name.Name, lines, mostFunctionLines)
			}
		}
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
}

// skippedFolder is filepath.SkipDir for a folder whose code this does not read: the author's, and
// what Go itself leaves out of a build (hidden folders, testdata).
func skippedFolder(path, name string) error {
	if path != "." && (strings.HasPrefix(name, ".") || name == "testdata") ||
		slices.Contains(authorsFolders, filepath.ToSlash(path)) {
		return filepath.SkipDir
	}
	return nil
}
