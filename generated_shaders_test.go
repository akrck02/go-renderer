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

// Hunter q, round 233: git diff --exit-code compares only the files git keeps. A new shader whose
// .shbin was never added (its .v.pica, go:generate line and go:embed committed, the binary left
// behind) passes the step: go generate makes the binary in the job, git diff does not see a file
// it does not track, and the build step that follows embeds the binary the job just made. The
// job is green, and every program that imports the package fails to build, as go:embed finds no
// file. The step must also fail on files go generate made that git does not keep.
func TestTheThreeDSJobFailsOnAShaderBinaryGitDoesNotKeep(test *testing.T) {
	test.Skip("hunter: the shader step's git diff ignores a generated .shbin git does not track (round 233)")
	workflow, err := os.ReadFile(testWorkflow)
	if err != nil {
		test.Fatal(err)
	}
	for _, check := range []string{"git status --porcelain", "ls-files --others", "git add --intent-to-add", "git add -N"} {
		if strings.Contains(string(workflow), check) {
			return
		}
	}
	test.Errorf("%s's shader step checks only the binaries git keeps: a new one never added passes", testWorkflow)
}
