package main

import (
	"os"
	"os/exec"
	"regexp"
	"testing"
)

// referenceForAnySystem is a package generate.py documents with no system of its own: go doc then
// reads it for the system of whoever runs the script.
var referenceForAnySystem = regexp.MustCompile(`\("([^"]+)", "[^"]+\.md", "", ""\)`)

// The reference is generated (docs/5-reference/generate.py) on whatever machine the author runs it,
// a Linux box or a Mac, and committed: a page written without a system of its own must read the
// same on either, or each machine rewrites it, and the one committed describes another system's
// build.
func TestAReferencePageWithoutASystemOfItsOwnIsTheSameOnLinuxAndOnMacOS(test *testing.T) {
	test.Skip("hunter: generate.py documents metal and windowloop for the system it runs on: on Linux metal's page shows the stub (\"Run fails: Metal is only on macOS\", no Renderer), on a Mac the real FlatWindow and SceneWindow, and windowloop's loses a line (severity 1, pre-existing)")
	script, err := os.ReadFile("docs/5-reference/generate.py")
	if err != nil {
		test.Fatal(err)
	}
	for _, listed := range referenceForAnySystem.FindAllStringSubmatch(string(script), -1) {
		folder := listed[1]
		if linux, macOS := documentation(test, folder, "linux"), documentation(test, folder, "darwin"); linux != macOS {
			test.Errorf("%s's reference differs on Linux and on macOS", folder)
		}
	}
}

// documentation is go doc's whole text of a package, read for a system, as generate.py reads it.
func documentation(test *testing.T, folder, system string) string {
	command := exec.Command("go", "doc", "-all", "./"+folder)
	command.Env = append(os.Environ(), "GOOS="+system, "CGO_ENABLED=1")
	output, err := command.Output()
	if err != nil {
		test.Fatalf("go doc %s for %s: %v", folder, system, err)
	}
	return string(output)
}
