package main

import (
	"go/build"
	"io/fs"
	"os"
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
// test runs meets is compiled at most (Android's job vets), never run: android/errors_test.go,
// which checks that each of android's codes has its own name, was such a file until its codes
// moved out of the android build. Each test file runs in one of the CI's test runs, or
// says by hand what runs it. The author's folders (metal, whose shader test needs macOS) are
// theirs to decide.
func TestEveryTestFileRunsInOneOfTheCIsTestRuns(test *testing.T) {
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

// runsSomewhere matches a test file's build constraint against testRuns, but the CI's tagged runs
// test only the overlay, and only the tests their -run filter names ("Small", "OwnFontsBuild" or
// "OwnIconsBuild"), and its WebAssembly run tests only the packages it lists. A smallfonts test
// in the overlay whose name lacks "Small", or a browser-only test in loaders, which the
// WebAssembly run leaves out, is built by none of the runs that test it, yet the guard counts it
// as run.
func TestATestTheCIsFiltersLeaveOutIsNotCountedAsRun(test *testing.T) {
	test.Skip("hunter: runsSomewhere reads build constraints only, not the tagged runs' -run filters or the WebAssembly run's packages (round 236)")
	files := map[string]string{
		"opengl/overlay/cut_fonts_test.go": "//go:build smallfonts\n\npackage overlay\n\nimport \"testing\"\n\nfunc TestTheCutFontsLackNothing(test *testing.T) {}\n",
		"loaders/fetched_test.go":          "//go:build js && wasm\n\npackage loaders\n\nimport \"testing\"\n\nfunc TestAFetchedFileIsRead(test *testing.T) {}\n",
	}
	root := test.TempDir()
	for name, source := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			test.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
			test.Fatal(err)
		}
		if runsSomewhere(test, path) {
			test.Errorf("%s counts as run, though no run of the CI tests it", name)
		}
	}
}
