package rules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// The gaps of the rules about where tests live and how errors carry codes, as guard_gaps_test.go
// holds the others: each names the smallest edit that breaks the rule and that the rule's own test
// lets through.

// TestEveryTestOfAPackagesBehaviourLivesInThatPackage reads tests written inside the package. One
// written in the external test package (package gles_test) that uses only graphics passes every
// other guard, where the same test in package gles fails.
func TestEveryExternalTestOfAPackagesBehaviourLivesInThatPackage(test *testing.T) {
	externals := map[string][]*ast.File{}
	files := token.NewFileSet()
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return err
		}
		parsed, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err == nil && strings.HasSuffix(parsed.Name.Name, "_test") {
			externals[filepath.Dir(path)] = append(externals[filepath.Dir(path)], parsed)
		}
		return err
	})
	if err != nil {
		test.Fatal(err)
	}
	for folder, tests := range externals {
		helpers := testHelpers(tests)
		for _, file := range tests {
			own := map[string]bool{ownImportName(file, folder): true}
			for _, misplaced := range testsOfOtherPackages(withoutOwnImport(file, folder), folder, own, helpers) {
				test.Errorf("%s: %s uses nothing of its package and tests %s", folder, misplaced.name, misplaced.other)
			}
		}
	}
}

// withoutOwnImport is a test file as testsOfOtherPackages reads it, without the import of the
// package it tests, which would count as another package.
func withoutOwnImport(file *ast.File, folder string) *ast.File {
	trimmed := *file
	trimmed.Imports = nil
	for _, spec := range file.Imports {
		if strings.Trim(spec.Path.Value, `"`) != module+"/"+filepath.ToSlash(folder) {
			trimmed.Imports = append(trimmed.Imports, spec)
		}
	}
	return &trimmed
}

// ownImportName is the name an external test file gives the package it tests.
func ownImportName(file *ast.File, folder string) string {
	for _, spec := range file.Imports {
		if strings.Trim(spec.Path.Value, `"`) != module+"/"+filepath.ToSlash(folder) {
			continue
		}
		if spec.Name != nil {
			return spec.Name.Name
		}
		return filepath.Base(folder)
	}
	return ""
}

// The error code tests look for errors.New and fmt.Errorf. A coded package that declares its own
// error type (type closedError struct{} with an Error method) makes errors without a code: gles
// returning one passes every other guard. A type that wraps another error (Unwrap) keeps the code
// of what it wraps, as browser's stoppedAfterDrawing does.
func TestEveryErrorTypeOfACodedPackageWrapsAnError(test *testing.T) {
	for _, folder := range foldersThatDeclareCodes(test) {
		methods := map[string]map[string]bool{} // each type's methods, by the type's name
		for _, path := range packageFiles(test, folder) {
			parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
			if err != nil {
				test.Fatal(err)
			}
			addMethods(methods, parsed)
		}
		for name, has := range methods {
			if has["Error"] && !has["Unwrap"] {
				test.Errorf("%s: %s is an error with no code, and wraps none", folder, name)
			}
		}
	}
}

// addMethods adds each method a file declares to its type's set.
func addMethods(methods map[string]map[string]bool, file *ast.File) {
	for _, declaration := range file.Decls {
		function, isFunction := declaration.(*ast.FuncDecl)
		if !isFunction || function.Recv == nil {
			continue
		}
		owner := receiverType(function.Recv)
		if methods[owner] == nil {
			methods[owner] = map[string]bool{}
		}
		methods[owner][function.Name.Name] = true
	}
}
