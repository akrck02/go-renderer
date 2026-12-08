package rules

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// fileMapHeading starts the list in a package comment that says where each part of the package
// is: loaders, scene and svg have one, so a newcomer finds where the sky or a stroke is without
// opening every file.
const fileMapHeading = "Where each part"

// mappedFile is a file's name as a map lists it, whole: gltf_sky.go, not the sky.go inside it.
var mappedFile = regexp.MustCompile(`(?:^|[^\w.-])([a-z0-9_]+\.go)\b`)

// A package's file map is only worth reading while it is true: every file of the package is in
// it, by its whole name, and it names no file that is gone. A file added, renamed or removed
// without the map fails here, not in a reader's search.
func TestEveryFileMapNamesEachFileOfItsPackageAndNoOther(test *testing.T) {
	maps := 0
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			return nil
		}
		if path != "." && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == "testdata") {
			return filepath.SkipDir
		}
		files := sourceFiles(test, path)
		mapped, found := fileMap(test, path, files)
		if !found {
			return nil
		}
		maps++
		for _, name := range files {
			if !slices.Contains(mapped, name) {
				test.Errorf("%s: the package comment's map does not name %s", path, name)
			}
		}
		for _, name := range mapped {
			if !slices.Contains(files, name) {
				test.Errorf("%s: the package comment's map names %s, which is not in the package", path, name)
			}
		}
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
	if maps == 0 {
		test.Errorf("no package comment has a map starting %q: the test checks nothing", fileMapHeading)
	}
}

// sourceFiles are the Go files of a folder, tests left out.
func sourceFiles(test *testing.T, folder string) []string {
	entries, err := os.ReadDir(folder)
	if err != nil {
		test.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") {
			names = append(names, name)
		}
	}
	return names
}

// fileMap is the files a folder's package comment maps, whole names in the order written, and
// whether it has a map at all.
func fileMap(test *testing.T, folder string, files []string) ([]string, bool) {
	for _, name := range files {
		parsed, err := parser.ParseFile(token.NewFileSet(), filepath.Join(folder, name), nil, parser.PackageClauseOnly|parser.ParseComments)
		if err != nil {
			test.Fatal(err)
		}
		comment := parsed.Doc.Text()
		start := strings.Index(comment, fileMapHeading)
		if start < 0 {
			continue
		}
		var mapped []string
		for _, found := range mappedFile.FindAllStringSubmatch(comment[start:], -1) {
			mapped = append(mapped, found[1])
		}
		return mapped, true
	}
	return nil, false
}
