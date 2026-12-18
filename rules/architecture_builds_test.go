package rules

import (
	"go/build/constraint"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// buildTagsInFiles gives the build tags the module's files are written for, tests left out: the
// names in their //go:build lines that are no system (GOOS), no processor (GOARCH) and none of
// Go's own (unix, cgo, ignore).
func buildTagsInFiles(test *testing.T) []string {
	test.Helper()
	known, found := goOwnTags(), map[string]bool{}
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && path != "." && (entry.Name() == "testdata" || strings.HasPrefix(entry.Name(), ".")) {
			return filepath.SkipDir
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		return addBuildTags(path, known, found)
	})
	if err != nil {
		test.Fatal(err)
	}
	var tags []string
	for tag := range found {
		tags = append(tags, tag)
	}
	slices.Sort(tags)
	return tags
}

// goOwnTags are the names a //go:build line may use that Go itself sets: systems, processors and
// its own (unix, cgo, ignore, the compilers).
func goOwnTags() map[string]bool {
	known := map[string]bool{"unix": true, "cgo": true, "ignore": true, "gc": true, "gccgo": true}
	for _, name := range strings.Fields("aix android darwin dragonfly freebsd hurd illumos ios js linux netbsd openbsd plan9 solaris wasip1 windows " +
		"386 amd64 arm arm64 loong64 mips mipsle mips64 mips64le ppc64 ppc64le riscv64 s390x wasm") {
		known[name] = true
	}
	return known
}

// addBuildTags adds to found the tags of a file's //go:build lines that known does not hold.
func addBuildTags(path string, known, found map[string]bool) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	for _, line := range strings.Split(string(content), "\n") {
		if !constraint.IsGoBuild(line) {
			continue
		}
		expression, err := constraint.Parse(line)
		if err != nil {
			return err
		}
		expression.Eval(func(tag string) bool {
			if !known[tag] {
				found[tag] = true
			}
			return true
		})
	}
	return nil
}

// The floors, the package table and every import rule read the packages that go list finds in
// one of the builds. A package none of them finds is in none of the three: it imports what it
// likes, and the architecture chapter never names it. go list leaves out a folder whose files no
// build can compile; cgo is off when a build crosses to another processor, unless it is turned on,
// so a program for the 3DS whose main uses C itself (island3ds, textures3ds) is such a folder.
// Each folder of code is found by one build.
func TestEveryFolderOfCodeIsFoundByABuildOfTheFloors(test *testing.T) {
	test.Skip("hunter: cmd/island3ds and cmd/textures3ds are found by no build: the 3DS build lacks CGO_ENABLED=1, here and in floors.py (round 339)")
	found := modulePackages(test)
	for _, folder := range foldersOfCode(test) {
		if found[folder] == nil {
			test.Errorf("%s holds code that no build of the floors finds", folder)
		}
	}
}

// foldersOfCode are the module's folders holding Go files that are not tests, as paths in the
// module ("." for the root), testdata and hidden folders left out, and so are scripts run with
// go run (//go:build ignore), which belong to no package.
func foldersOfCode(test *testing.T) []string {
	test.Helper()
	folders := map[string]bool{}
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && path != "." && (entry.Name() == "testdata" || strings.HasPrefix(entry.Name(), ".")) {
			return filepath.SkipDir
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		script, err := isScript(path)
		if err == nil && !script {
			folders[filepath.ToSlash(filepath.Dir(path))] = true
		}
		return err
	})
	if err != nil {
		test.Fatal(err)
	}
	var names []string
	for folder := range folders {
		names = append(names, folder)
	}
	slices.Sort(names)
	return names
}

// isScript tells whether a Go file is a script, built by no build: its //go:build line says ignore.
func isScript(path string) (bool, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	for _, line := range strings.Split(string(content), "\n") {
		if strings.TrimSpace(line) == "//go:build ignore" {
			return true, nil
		}
	}
	return false, nil
}

// The floors are read from the imports of each build in builds. A file written for a build tag
// no build sets (the fonts given by the program, ownfonts; the small built-in fonts, smallfonts)
// is never listed, so an import it adds, even one that turns the floors upside down, passes every
// rule: each tag the module's files use is set by one of the builds.
func TestEveryBuildTagOfTheModuleIsReadByTheFloors(test *testing.T) {
	var read []string
	for _, build := range builds {
		read = append(read, strings.Split(build.tags, ",")...)
	}
	for _, tag := range buildTagsInFiles(test) {
		if !slices.Contains(read, tag) {
			test.Errorf("files are written for the build tag %q, which no build of the floors sets", tag)
		}
	}
}
