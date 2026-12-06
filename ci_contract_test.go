package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// testWorkflow is the CI's workflow, which lists the packages its WebAssembly and 32-bit jobs test.
const testWorkflow = ".github/workflows/test.yaml"

// modulePath is the module's import path, which go list prints before each package's folder.
const modulePath = "github.com/akrck02/go-renderer"

// listedPackages are the package patterns (./scene/..., ./gles) on the workflow's first "run: go
// test" line that holds marker.
func listedPackages(test *testing.T, marker string) []string {
	test.Helper()
	workflow, err := os.ReadFile(testWorkflow)
	if err != nil {
		test.Fatal(err)
	}
	for line := range strings.Lines(string(workflow)) {
		if strings.Contains(line, "run: go test") && strings.Contains(line, marker) {
			return regexp.MustCompile(`\./[\w/.]*`).FindAllString(line, -1)
		}
	}
	test.Fatalf("%s has no go test line with %q", testWorkflow, marker)
	return nil
}

// coveredBy tells whether a package folder (./viewpoint) is one of the patterns.
func coveredBy(folder string, patterns []string) bool {
	return slices.ContainsFunc(patterns, func(pattern string) bool {
		if tree, isTree := strings.CutSuffix(pattern, "/..."); isTree {
			return folder == tree || strings.HasPrefix(folder, tree+"/")
		}
		return folder == pattern
	})
}

// testedPackagesOf are the module's packages with tests that go list finds for the arguments,
// as folders (./viewpoint), with the environment's GOOS and GOARCH set as given.
func testedPackagesOf(test *testing.T, environment []string, arguments ...string) []string {
	test.Helper()
	format := []string{"list", "-deps", "-f", "{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}"}
	command := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), append(format, arguments...)...)
	command.Env = append(os.Environ(), environment...)
	output, err := command.Output()
	if err != nil {
		test.Fatalf("go list %v: %v", arguments, err)
	}
	var folders []string
	for line := range strings.Lines(string(output)) {
		if path, ours := strings.CutPrefix(strings.TrimSpace(line), modulePath); ours {
			folders = append(folders, "."+path)
		}
	}
	return folders
}

// The browser job tests "every package a web page uses" as WebAssembly (docs/8-contributing.md).
// Its list was written by hand, and viewpoint, the Lens maths moved out of camera, which every
// page imports through camera and the scene renderer, was never added: its tests, aspect and
// rays among them, run only on the desktop. Every tested package of the module that a page's
// programs import is in the job's list.
func TestTheBrowserJobTestsEveryPackageAWebPageImports(test *testing.T) {
	test.Skip("hunter: viewpoint, which every web page imports, is not in the CI's WebAssembly test list (round 219)")
	listed := listedPackages(test, "go_js_wasm_exec")
	for _, folder := range testedPackagesOf(test, []string{"GOOS=js", "GOARCH=wasm"}, "./browser", "./cmd/web-island", "./cmd/web-emoji") {
		if !coveredBy(folder, listed) {
			test.Errorf("a web page imports %s, whose tests the browser job does not run", folder)
		}
	}
}

// The 32-bit job exists for "the 3DS and older phones", where int has 32 bits
// (docs/8-contributing.md), yet it tests neither the 3DS's package, whose layouts, textures and
// vertex sizes are plain Go tested on the computer, nor Android's internal packages, which read a
// phone's keys, pointers and crash reports: both pass with GOARCH=386, and no job would see them
// stop. The 32-bit job tests the plain-Go parts of the platforms it is there for.
func TestTheThirtyTwoBitJobTestsThePlatformsItIsFor(test *testing.T) {
	test.Skip("hunter: the 32-bit job leaves out nintendo3ds and android's internal packages (round 219)")
	listed := listedPackages(test, "./gles ./internal/...")
	for _, folder := range testedPackagesOf(test, []string{"GOARCH=386", "CGO_ENABLED=0"}, "./nintendo3ds", "./android/internal/...") {
		if strings.HasPrefix(folder, "./nintendo3ds") || strings.HasPrefix(folder, "./android/") {
			if !coveredBy(folder, listed) {
				test.Errorf("%s, for a 32-bit platform, is not in the 32-bit job", folder)
			}
		}
	}
}

// roadmap is the page that says what is done and what is open.
const roadmap = "docs/6-project/2-roadmap.md"

// The roadmap still lists as open what the workflow already does: "the tests that draw skip in CI
// today, which has no display", while the test job runs every test under xvfb-run with
// GO_RENDERER_SCREEN_TESTS; and "Android and the 3DS in CI ... whether Go Renderer gets its own
// job is open", while the workflow has an android job and a nintendo3ds job. A reader deciding
// what to work on, or what CI proves, reads the opposite of what is true.
func TestTheRoadmapSaysNothingOfTheCIThatTheWorkflowContradicts(test *testing.T) {
	test.Skip("hunter: the roadmap says CI has no display and no Android or 3DS job; it has all three (round 219)")
	page, err := os.ReadFile(roadmap)
	if err != nil {
		test.Fatal(err)
	}
	workflow, err := os.ReadFile(testWorkflow)
	if err != nil {
		test.Fatal(err)
	}
	for _, claim := range []struct{ roadmapSays, workflowHas string }{
		{"which has no display", "xvfb-run"},
		{"Whether Go Renderer gets its own job is open", "  nintendo3ds:"},
	} {
		if strings.Contains(string(page), claim.roadmapSays) && strings.Contains(string(workflow), claim.workflowHas) {
			test.Errorf("the roadmap says %q, and the workflow has %q", claim.roadmapSays, claim.workflowHas)
		}
	}
}
