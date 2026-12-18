package rules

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
	job                  string // the workflow's job it is a step of
	system, architecture string
	tags                 []string
	filter               *regexp.Regexp
	packages             []string
}

// toolTests are test files that skip without a tool only one job of the CI installs, with that
// job: run in any other, they pass without testing anything.
var toolTests = map[string]string{
	"platform/nintendo3ds/memory_test.go": "nintendo3ds",
}

// macTests are test files that build only on macOS, for which the CI has no runner: they draw
// through Metal, so a Linux runner could not run them anyway. darwin-check type-checks them, and
// the author runs them on the Mac.
var macTests = []string{"water/sources_metal_darwin_test.go"}

// workflowTestRuns are the go test commands of testWorkflow, read from its lines: a step's env
// sets GOOS and GOARCH, a "for tags in ..." loop gives a command each of its tag sets.
func workflowTestRuns(test *testing.T) []testRun {
	test.Helper()
	workflow, err := os.ReadFile(testWorkflow)
	if err != nil {
		test.Fatal(err)
	}
	var runs []testRun
	job, system, architecture, loopTags := "", "linux", "amd64", []string(nil)
	for line := range strings.Lines(string(workflow)) {
		trimmed := strings.TrimSpace(line)
		if found := workflowJob.FindStringSubmatch(strings.TrimRight(line, "\n")); found != nil {
			job = found[1]
		}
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
			runs = append(runs, testRunsOf(line, job, system, architecture, loopTags)...)
		}
	}
	return runs
}

// packageArgument is a package pattern of a go test command: ./gles, ./scene/..., or the
// module's root folder alone (.).
var packageArgument = regexp.MustCompile(`^\.(/[\w/.]*)?$`)

// packagesOf are the package patterns a go test command tests.
func packagesOf(command string) []string {
	var patterns []string
	for _, word := range strings.Fields(command) {
		if packageArgument.MatchString(word) {
			patterns = append(patterns, word)
		}
	}
	return patterns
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
func testRunsOf(line, job, system, architecture string, loopTags []string) []testRun {
	command := goTestCommand.FindStringSubmatch(line)[1]
	command, _, _ = strings.Cut(command, " || ")
	command, _, _ = strings.Cut(command, " && ")
	run := testRun{job: job, system: system, architecture: architecture,
		packages: packagesOf(command)}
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

// runsThatCanRun are the runs a test file proves something in: for a file of toolTests, only those
// of the job that installs its tool.
func runsThatCanRun(runs []testRun, path string) []testRun {
	job, needsATool := toolTests[path]
	if !needsATool {
		return runs
	}
	return slices.DeleteFunc(slices.Clone(runs), func(run testRun) bool { return run.job != job })
}

// A test proves a promise only when it runs. A test that none of the CI's test runs builds, lists
// or lets through its -run filter is compiled at most (Android's job vets), never run:
// platform/android/errors_test.go, which checks that each of android's codes has its own name, was
// such a file until its codes moved out of the android build. Each test file runs in one of the
// CI's test runs. The author's folders (metal, whose shader test needs macOS) are theirs to decide.
func TestEveryTestFileRunsInOneOfTheCIsTestRuns(test *testing.T) {
	runs := workflowTestRuns(test)
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && path != "." && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == "testdata") {
			return filepath.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(path, "_test.go") || isAuthors(path) || slices.Contains(macTests, filepath.ToSlash(path)) {
			return nil
		}
		if !runsSomewhere(test, runsThatCanRun(runs, filepath.ToSlash(path)), ".", filepath.ToSlash(path)) {
			test.Errorf("%s has a test none of the CI's test runs runs", path)
		}
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
}

// A build constraint is not enough: a run counts only for the tests its -run filter lets through
// and the packages it lists. A smallfonts test in the overlay whose name lacks "Small" runs nowhere
// if the smallfonts run is filtered to "Small", as the CI's was until round 122; a browser-only test
// in gltf, which the WebAssembly run leaves out, runs nowhere in the CI. The guard says so.
func TestATestTheCIsFiltersLeaveOutIsNotCountedAsRun(test *testing.T) {
	filtered := testRunsOf("go test -tags smallfonts -count=1 -run Small ./overlay/...", "test", "linux", "amd64", nil)
	cases := []struct {
		name, source string
		runs         []testRun
	}{
		{"overlay/cut_fonts_test.go", "//go:build smallfonts\n\npackage overlay\n\nimport \"testing\"\n\nfunc TestTheCutFontsLackNothing(test *testing.T) {}\n", filtered},
		{"gltf/fetched_test.go", "//go:build js && wasm\n\npackage gltf\n\nimport \"testing\"\n\nfunc TestAFetchedFileIsRead(test *testing.T) {}\n", workflowTestRuns(test)},
	}
	root := test.TempDir()
	for _, file := range cases {
		path := filepath.Join(root, filepath.FromSlash(file.name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			test.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(file.source), 0o644); err != nil {
			test.Fatal(err)
		}
		if runsSomewhere(test, file.runs, root, file.name) {
			test.Errorf("%s counts as run, though no run tests it", file.name)
		}
	}
}

// A test that skips without a tool counts as run only in the job that installs the tool: the main
// job's go test ./... runs the TinyGo garbage test too, where it skips and proves nothing.
func TestATestThatNeedsAToolCountsOnlyInTheJobThatHasIt(test *testing.T) {
	runs := workflowTestRuns(test)
	for path, job := range toolTests {
		elsewhere := slices.DeleteFunc(slices.Clone(runs), func(run testRun) bool { return run.job == job })
		if !runsSomewhere(test, elsewhere, ".", path) {
			continue
		}
		if runsSomewhere(test, runsThatCanRun(elsewhere, path), ".", path) {
			test.Errorf("%s counts as run outside %s, which alone has its tool", path, job)
		}
	}
}

// A test file that skips without TinyGo proves something only in the job that installs it, so
// toolTests ties it to that job, and TestATestThatNeedsAToolCountsOnlyInTheJobThatHasIt holds the
// job to running it. A file that looks for TinyGo and is not listed would count as run by the
// main job's go test ./..., where it skips: the 3DS job's step could go and every guard would pass.
func TestEveryTestFileThatLooksForTinyGoIsTiedToTheJobThatHasIt(test *testing.T) {
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return err
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		slashed := filepath.ToSlash(path)
		lookingForTinyGo := "LookPath(" + `"tinygo"` + ")" // in two parts, so this file does not match
		if strings.Contains(string(source), lookingForTinyGo) && toolTests[slashed] == "" {
			test.Errorf("%s skips without TinyGo, and toolTests does not tie it to the job that has it", slashed)
		}
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
}

// tinyGoCommand is a workflow line that runs TinyGo itself, which fails the step where TinyGo is
// missing: tinygo version, tinygo build.
var tinyGoCommand = regexp.MustCompile(`(?m)^\s*(- )?(run: )?tinygo `)

// tinyGoRequired is the line of a step's env that makes the TinyGo tests fail rather than skip
// without TinyGo (nintendo3ds's tinyGoRequired), and underTinyGo a step's go test that runs them.
var (
	tinyGoRequired = regexp.MustCompile(`(?m)^\s+GO_RENDERER_TINYGO_REQUIRED: "1"$`)
	underTinyGo    = regexp.MustCompile(`go test .*-run [^ ]*UnderTinyGo`)
)

// failsWithoutTinyGo tells whether a job fails where TinyGo is missing: one of its steps runs
// tinygo, or the step that runs the TinyGo tests sets, on itself, the variable that makes them
// fail. Set on another step, the variable reaches none of them.
func failsWithoutTinyGo(job string) bool {
	if tinyGoCommand.MatchString(job) {
		return true
	}
	for step := range strings.SplitSeq(job, "\n      - ") {
		if underTinyGo.MatchString(step) && tinyGoRequired.MatchString(step) {
			return true
		}
	}
	return false
}

// The 3DS job builds every 3DS program, so a program that does not build fails it: TinyGo must be
// there for that, and its tests skip where it is not, as in every other job. The job's own build
// step once ran tinygo, and failed without it; its tests alone pass with every one skipped, a
// TinyGo download that put nothing on the PATH included. A step that runs tinygo, or tells the
// tests that TinyGo must be there, keeps the job honest.
func TestTheThreeDSJobFailsWithoutTinyGo(test *testing.T) {
	workflow, err := os.ReadFile(testWorkflow)
	if err != nil {
		test.Fatal(err)
	}
	job := threeDSJob(string(workflow))
	if job == "" {
		test.Fatal("the workflow has no nintendo3ds job")
	}
	if !failsWithoutTinyGo(job) {
		test.Error("no step of the nintendo3ds job runs tinygo, and its TinyGo tests' step does not set GO_RENDERER_TINYGO_REQUIRED: without TinyGo the job passes with them skipped")
	}
}

// threeDSJob is the nintendo3ds job of a workflow's text, "" when it has none.
func threeDSJob(workflow string) string {
	start := strings.Index(workflow, "\n  nintendo3ds:\n")
	if start < 0 {
		return ""
	}
	job := workflow[start+1:]
	if next := regexp.MustCompile(`\n  [\w-]+:\n`).FindStringIndex(job[1:]); next != nil {
		job = job[:next[0]+1]
	}
	return job
}

// A GO_RENDERER_TINYGO_REQUIRED set on another step of the 3DS job than the one that runs the
// TinyGo tests reaches none of them: they skip without TinyGo, and the job passes having built
// nothing, as before round 250. The guard above must refuse that workflow.
func TestTheGuardRefusesTheRequiredVariableOnAnotherStep(test *testing.T) {
	workflow, err := os.ReadFile(testWorkflow)
	if err != nil {
		test.Fatal(err)
	}
	const required = "          GO_RENDERER_TINYGO_REQUIRED: \"1\"\n"
	const shaderStep = "      - name: The shader binaries are the ones their sources make\n"
	text := string(workflow)
	if strings.Count(text, required) != 1 || strings.Count(text, shaderStep) != 1 {
		test.Fatal("the 3DS job's variable or its shader step is not once in the workflow")
	}
	moved := strings.Replace(text, required, "", 1)
	moved = strings.Replace(moved, shaderStep, shaderStep+"        env:\n"+required, 1)
	if failsWithoutTinyGo(threeDSJob(moved)) {
		test.Error("the guard passes a 3DS job whose TinyGo tests run without GO_RENDERER_TINYGO_REQUIRED, set on its shader step")
	}
}
