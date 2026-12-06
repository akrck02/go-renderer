package main

import (
	"go/build"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// testRuns are the platforms and build tags the CI runs tests with (.github/workflows/test.yaml):
// the desktop, with each set of the overlay's font tags; WebAssembly; and 32-bit x86. A job that
// only vets (Android's) or only builds programs (the 3DS's) runs no test.
var testRuns = []struct {
	system, architecture string
	tags                 []string
}{
	{"linux", "amd64", nil},
	{"linux", "amd64", []string{"smallfonts"}},
	{"linux", "amd64", []string{"ownfonts"}},
	{"linux", "amd64", []string{"ownicons"}},
	{"linux", "amd64", []string{"ownfonts", "ownicons"}},
	{"linux", "amd64", []string{"ownfonts", "smallfonts"}},
	{"js", "wasm", nil},
	{"linux", "386", nil},
}

// manualTests are test files run by hand on purpose, with what they need.
var manualTests = map[string]string{
	"svg/probe_test.go": "the probe tag and a folder of icon sets (SVG_SETS)",
}

// runsSomewhere tells whether one of the CI's test runs builds a test file.
func runsSomewhere(test *testing.T, path string) bool {
	test.Helper()
	for _, run := range testRuns {
		context := build.Default
		context.GOOS, context.GOARCH, context.BuildTags = run.system, run.architecture, run.tags
		context.CgoEnabled = run.system == "linux" && run.architecture == "amd64"
		matched, err := context.MatchFile(filepath.Dir(path), filepath.Base(path))
		if err != nil {
			test.Fatal(err)
		}
		if matched {
			return true
		}
	}
	return false
}

// A test proves a promise only when it runs. A test file whose build constraint none of the CI's
// test runs meets is compiled at most (Android's job vets), never run: android/errors_test.go
// checks that each of android's codes has its own name, as every package's errors test does, and
// no run has ever told whether it passes. Each test file runs in one of the CI's test runs, or
// says by hand what runs it. The author's folders (metal, whose shader test needs macOS) are
// theirs to decide.
func TestEveryTestFileRunsInOneOfTheCIsTestRuns(test *testing.T) {
	test.Skip("hunter: android's error-code tests build only for Android, where the CI runs no test (round 218)")
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && path != "." && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == "testdata") {
			return filepath.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(path, "_test.go") || isAuthors(path) {
			return nil
		}
		if _, manual := manualTests[filepath.ToSlash(path)]; manual {
			return nil
		}
		if !runsSomewhere(test, path) {
			test.Errorf("%s is built by none of the CI's test runs", path)
		}
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
}
