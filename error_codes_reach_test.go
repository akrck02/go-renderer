package main

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A package that declares codes in its errors.go has taken up the rule that every error carries
// one, whether or not its folder is in codedPackages: a list kept by hand forgets the packages added
// after it, and the command line tools print their errors to people who search for the code.
func TestEveryPackageThatDeclaresCodesMakesNoErrorWithoutOne(test *testing.T) {
	test.Skip("hunter: cmd/visor declares codes in its errors.go but makes errUsage with errors.New, and the root test never reads it because codedPackages lists five folders by hand (severity 1, regression 897830f)")
	files := token.NewFileSet()
	for _, folder := range foldersThatDeclareCodes(test) {
		for _, path := range packageFiles(test, folder) {
			parsed, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
			if err != nil {
				test.Fatal(err)
			}
			for _, maker := range uncodedErrorsIn(parsed) {
				test.Errorf("%s makes an error without a code, though its package declares codes",
					files.Position(maker.Pos()))
			}
		}
	}
}

// foldersThatDeclareCodes are the folders whose errors.go calls failure.Define.
func foldersThatDeclareCodes(test *testing.T) []string {
	var folders []string
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.Name() != "errors.go" {
			return err
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(source), "failure.Define(") {
			folders = append(folders, filepath.Dir(path))
		}
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
	return folders
}

// packageFiles are a folder's Go files, without its tests and without the tools built only with the
// ignore tag.
func packageFiles(test *testing.T, folder string) []string {
	entries, err := os.ReadDir(folder)
	if err != nil {
		test.Fatal(err)
	}
	var paths []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		path := filepath.Join(folder, name)
		source, err := os.ReadFile(path)
		if err != nil {
			test.Fatal(err)
		}
		if !strings.HasPrefix(string(source), "//go:build ignore") {
			paths = append(paths, path)
		}
	}
	return paths
}
