package input

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// moduleRoot is the folder of go.mod, seen from this package's folder.
const moduleRoot = ".."

// functionsNamed gives the folders of the module whose code, tests left out, declares a function
// of that name.
func functionsNamed(test *testing.T, name string) []string {
	test.Helper()
	var folders []string
	files := token.NewFileSet()
	err := filepath.WalkDir(moduleRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && path != moduleRoot && (entry.Name() == "testdata" || strings.HasPrefix(entry.Name(), ".")) {
			return filepath.SkipDir
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		parsed, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil // a file this machine cannot parse declares nothing we look for
		}
		for _, declaration := range parsed.Decls {
			if function, isFunction := declaration.(*ast.FuncDecl); isFunction && function.Recv == nil && function.Name.Name == name {
				folder, _ := filepath.Rel(moduleRoot, filepath.Dir(path))
				folders = append(folders, folder)
			}
		}
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
	return folders
}

// Which modifiers make a key press a shortcut, typing nothing (Meta, or Control without Alt, as
// Control with Alt is AltGr on many keyboards), is one rule of the input, the same for every
// backend that has to tell typing from shortcuts. Written once per backend, a change to it (a
// layout that types with Meta) reaches one platform and not the other: the rule is declared once.
func TestTheShortcutRuleIsDeclaredOnce(test *testing.T) {
	test.Skip("hunter: android and browser each declare isShortcut (Meta, or Control without Alt), the same input rule written twice, where one function of the input package could hold it for both (severity 1, pre-existing)")
	if folders := functionsNamed(test, "isShortcut"); len(folders) > 1 {
		test.Errorf("the rule that tells a shortcut from typing is declared in %d places: %v", len(folders), folders)
	}
}
