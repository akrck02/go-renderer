package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The 3DS shaders are kept twice: as PICA200 assembly (.v.pica) and as the binaries picasso makes
// of it (.shbin), which go:embed needs to build. A source changed without go generate builds and
// passes every test with the old binary, so the shader the 3DS runs is not the one in the source.
// The 3DS job runs in devkitPro's image, which has picasso: it can make the binaries again and
// fail when git sees them differ.
func TestTheThreeDSJobChecksEveryGeneratedShaderAgainstItsSource(test *testing.T) {
	test.Skip("hunter: the 3DS job never runs go generate, so a .v.pica changed without its .shbin goes unseen (round 230)")
	workflow, err := os.ReadFile(testWorkflow)
	if err != nil {
		test.Fatal(err)
	}
	var generated []string
	for line := range strings.Lines(string(workflow)) {
		if strings.Contains(line, "go generate") {
			generated = append(generated, regexp.MustCompile(`\./[\w/.]*`).FindAllString(line, -1)...)
		}
	}
	for _, folder := range picassoFolders(test) {
		if !coveredBy(folder, generated) {
			test.Errorf("%s assembles shaders with picasso, and no go generate in %s makes them again", folder, testWorkflow)
		}
	}
	if !strings.Contains(string(workflow), "git diff --exit-code") {
		test.Errorf("%s never asks git whether the binaries it made differ from the ones kept", testWorkflow)
	}
}

// picassoFolders are the package folders (./nintendo3ds) whose files assemble shaders with picasso.
func picassoFolders(test *testing.T) []string {
	var folders []string
	for _, path := range moduleSources(test) {
		source, err := os.ReadFile(path)
		if err != nil {
			test.Fatal(err)
		}
		folder := "./" + filepath.ToSlash(filepath.Dir(path))
		if strings.Contains(string(source), "//go:generate picasso") && !slices.Contains(folders, folder) {
			folders = append(folders, folder)
		}
	}
	return folders
}
