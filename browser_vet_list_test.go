package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// Hunter q, round 228: the contributing chapter's CI table says the browser job runs "go vet with
// GOOS=js GOARCH=wasm of every package a web page uses". The vet line was written by hand: it
// leaves out web-emoji's own program, failure and viewpoint, which every page imports, so vet's
// checks never read them as WebAssembly. TestTheCITableNamesExactlyTheWorkflowJobs checks the
// table's job names only, not what each row says the job does.

// vetPackages are the package patterns of the workflow's first "run: go vet" line that holds marker.
func vetPackages(test *testing.T, marker string) []string {
	test.Helper()
	workflow, err := os.ReadFile(testWorkflow)
	if err != nil {
		test.Fatal(err)
	}
	for line := range strings.Lines(string(workflow)) {
		if strings.Contains(line, "run: go vet") && strings.Contains(line, marker) {
			return regexp.MustCompile(`\./[\w/.-]*`).FindAllString(line, -1)
		}
	}
	test.Fatalf("%s has no go vet line with %q", testWorkflow, marker)
	return nil
}

// importedPackagesOf are the module's packages the arguments are or import, as folders
// (./viewpoint), built for WebAssembly.
func importedPackagesOf(test *testing.T, arguments ...string) []string {
	test.Helper()
	command := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), append([]string{"list", "-deps"}, arguments...)...)
	command.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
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

// The browser job vets, as WebAssembly, every package of the module a web page uses, as the
// contributing chapter says it does.
func TestTheBrowserJobVetsEveryPackageAWebPageUses(test *testing.T) {
	test.Skip("hunter: the browser job's vet line leaves out cmd/web-emoji, failure and viewpoint (round 228)")
	listed := vetPackages(test, "./browser")
	for _, folder := range importedPackagesOf(test, "./browser", "./cmd/web-island", "./cmd/web-emoji") {
		if !coveredBy(folder, listed) {
			test.Errorf("a web page uses %s, which the browser job does not vet", folder)
		}
	}
}
