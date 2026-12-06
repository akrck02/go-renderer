package main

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

// shortFunctionPackages are the folders, with what is under them, whose functions this holds to
// mostFunctionLines: the overlay, OpenGL ES, the window's loop and what they read fonts with.
var shortFunctionPackages = []string{"opengl", "gles", "windowloop", "window", "frameloop",
	"internal/colourfont", "internal/fontfiles"}

// authorsFiles hold lines the author wrote by hand, which these rules do not reshape.
var authorsFiles = []string{"opengl/opengl.go", "opengl/renderer.go", "opengl/window.go"}

// Every function of the drawing packages does one job, so it fits on a screen and its name says
// what it does.
func TestEveryFunctionOfTheDrawingPackagesIsShort(test *testing.T) {
	files := token.NewFileSet()
	for _, folder := range shortFunctionPackages {
		err := filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") ||
				slices.Contains(authorsFiles, filepath.ToSlash(path)) {
				return err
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
}
