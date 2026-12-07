package main

import (
	"go/ast"
	"go/build"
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

// testRun is one go test command of the CI's workflow: the system and architecture it builds
// for, its build tags, its -run filter (nil when it runs every test) and the package patterns
// it tests.
type testRun struct {
	system, architecture string
	tags                 []string
	filter               *regexp.Regexp
	packages             []string
}

// manualTests are test files run by hand on purpose, with what they need.
var manualTests = map[string]string{
	"svg/probe_test.go": "the probe tag and a folder of icon sets (SVG_SETS)",
}

// workflowTestRuns are the go test commands of testWorkflow, read from its lines: a step's env
// sets GOOS and GOARCH, a "for tags in ..." loop gives a command each of its tag sets.
func workflowTestRuns(test *testing.T) []testRun {
	test.Helper()
	workflow, err := os.ReadFile(testWorkflow)
	if err != nil {
		test.Fatal(err)
	}
	var runs []testRun
	system, architecture, loopTags := "linux", "amd64", []string(nil)
	for line := range strings.Lines(string(workflow)) {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "- "):
			system, architecture, loopTags = "linux", "amd64", nil // a new step
		case strings.HasPrefix(trimmed, "GOOS:"):
			system = strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "GOOS:")), `"`)
		case strings.HasPrefix(trimmed, "GOARCH:"):
			architecture = strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "GOARCH:")), `"`)
		case strings.HasPrefix(trimmed, "for tags in "):
			list, _, _ := strings.Cut(strings.TrimPrefix(trimmed, "for tags in "), ";")
			loopTags = loopTagSets.FindAllString(list, -1)
		}
		if strings.Contains(line, "go test ") {
			runs = append(runs, testRunsOf(line, system, architecture, loopTags)...)
		}
	}
	return runs
}

// loopTagSets are the words, or quoted groups of words, of a shell for loop's list.
var loopTagSets = regexp.MustCompile(`"[^"]*"|[\w]+`)

// goTestCommand is what follows go test on a line: its flags and its packages.
var goTestCommand = regexp.MustCompile(`go test (.*)`)

// tagsFlag and runFlag are a command's -tags and -run values, quoted or not.
var (
	tagsFlag = regexp.MustCompile(`-tags ("[^"]*"|\S+)`)
	runFlag  = regexp.MustCompile(`-run ('[^']*'|"[^"]*"|\S+)`)
)

// testRunsOf is the test run, or the runs of a tag loop, that one workflow line holds.
func testRunsOf(line, system, architecture string, loopTags []string) []testRun {
	command := goTestCommand.FindStringSubmatch(line)[1]
	command, _, _ = strings.Cut(command, " || ")
	command, _, _ = strings.Cut(command, " && ")
	run := testRun{system: system, architecture: architecture,
		packages: regexp.MustCompile(`\./[\w/.]*`).FindAllString(command, -1)}
	if found := runFlag.FindStringSubmatch(command); found != nil {
		run.filter = regexp.MustCompile(strings.Trim(found[1], `'"`))
	}
	tags := tagsFlag.FindStringSubmatch(command)
	if tags == nil {
		return []testRun{run}
	}
	sets := []string{strings.Trim(tags[1], `"`)}
	if sets[0] == "$tags" {
		sets = loopTags
	}
	var runs []testRun
	for _, set := range sets {
		tagged := run
		tagged.tags = strings.Fields(strings.Trim(set, `"`))
		runs = append(runs, tagged)
	}
	return runs
}

// runsSomewhere tells whether every test of a file runs in one of the runs: one that builds the
// file, tests its package and lets the test's name through its filter. A file with no test (a
// helper) needs only a run that builds it. path is the file's slash path in the module; root is
// the module's folder on disk.
func runsSomewhere(test *testing.T, runs []testRun, root, path string) bool {
	test.Helper()
	names := testNamesIn(test, filepath.Join(root, filepath.FromSlash(path)))
	if len(names) == 0 {
		names = []string{""}
	}
	for _, name := range names {
		if !slices.ContainsFunc(runs, func(run testRun) bool { return run.runs(test, root, path, name) }) {
			return false
		}
	}
	return true
}

// runs tells whether a run builds a file, tests its package and lets a test of that name
// through ("" for none: any filter).
func (run testRun) runs(test *testing.T, root, path, name string) bool {
	folder := "./" + filepath.ToSlash(filepath.Dir(filepath.FromSlash(path)))
	if folder == "./." {
		folder = "."
	}
	if !coveredBy(folder, run.packages) || name != "" && run.filter != nil && !run.filter.MatchString(name) {
		return false
	}
	context := build.Default
	context.GOOS, context.GOARCH, context.BuildTags = run.system, run.architecture, run.tags
	context.CgoEnabled = run.system == "linux" && run.architecture == "amd64"
	full := filepath.Join(root, filepath.FromSlash(path))
	matched, err := context.MatchFile(filepath.Dir(full), filepath.Base(full))
	if err != nil {
		test.Fatal(err)
	}
	return matched
}

// testNamesIn are the names of a file's tests and examples, which go test runs.
func testNamesIn(test *testing.T, path string) []string {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		test.Fatal(err)
	}
	var names []string
	for _, declaration := range file.Decls {
		function, isFunction := declaration.(*ast.FuncDecl)
		if isFunction && function.Recv == nil &&
			(strings.HasPrefix(function.Name.Name, "Test") || strings.HasPrefix(function.Name.Name, "Example")) {
			names = append(names, function.Name.Name)
		}
	}
	return names
}

// A test proves a promise only when it runs. A test that none of the CI's test runs builds, lists
// or lets through its -run filter is compiled at most (Android's job vets), never run: android/errors_test.go,
// which checks that each of android's codes has its own name, was such a file until its codes
// moved out of the android build. Each test file runs in one of the CI's test runs, or
// says by hand what runs it. The author's folders (metal, whose shader test needs macOS) are
// theirs to decide.
func TestEveryTestFileRunsInOneOfTheCIsTestRuns(test *testing.T) {
	runs := workflowTestRuns(test)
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
		if !runsSomewhere(test, runs, ".", filepath.ToSlash(path)) {
			test.Errorf("%s has a test none of the CI's test runs runs", path)
		}
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
}

// A build constraint is not enough: the CI's tagged runs test only the overlay, and only the
// tests their -run filter names ("Small", "OwnFontsBuild" or "OwnIconsBuild"), and its
// WebAssembly run tests only the packages it lists. A smallfonts test in the overlay whose name
// lacks "Small", or a browser-only test in loaders, which the WebAssembly run leaves out, runs
// nowhere, and the guard says so.
func TestATestTheCIsFiltersLeaveOutIsNotCountedAsRun(test *testing.T) {
	files := map[string]string{
		"opengl/overlay/cut_fonts_test.go": "//go:build smallfonts\n\npackage overlay\n\nimport \"testing\"\n\nfunc TestTheCutFontsLackNothing(test *testing.T) {}\n",
		"loaders/fetched_test.go":          "//go:build js && wasm\n\npackage loaders\n\nimport \"testing\"\n\nfunc TestAFetchedFileIsRead(test *testing.T) {}\n",
	}
	runs, root := workflowTestRuns(test), test.TempDir()
	for name, source := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			test.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
			test.Fatal(err)
		}
		if runsSomewhere(test, runs, root, name) {
			test.Errorf("%s counts as run, though no run of the CI tests it", name)
		}
	}
}
