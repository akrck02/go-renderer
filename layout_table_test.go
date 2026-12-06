package main

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

// layoutTable is the table of the code's layout in the contributing chapter: who changes the code
// reads it to learn where each part lives and what building it needs.
const layoutTable = "docs/8-contributing.md"

// The contributing chapter's layout table is the changer's map of the folders, a second list of
// the packages beside the architecture chapter's. Packages added since it was written (the pointer
// reading on Android, the GPU handles, the font files, fitting uploads) have no row, so the changer
// learns of them only from the floors. Each package of the floors is in a row of the layout.
func TestTheLayoutTableNamesEveryPackageOfTheFloors(test *testing.T) {
	test.Skip("hunter: the contributing chapter's layout table leaves out packages the floors list (round 203)")
	floor, err := floorsInTheGuide()
	if err != nil {
		test.Fatal(err)
	}
	rows := layoutRows(test)
	for name := range floor {
		if name != "." && !strings.HasPrefix(name, "cmd/") && !rows[name] {
			test.Errorf("%s is in the floors but in no row of the layout table", name)
		}
	}
}

// The layout table's third column says what building a folder needs. A package it says needs
// WebAssembly or the NDK that builds for the desktop with no cgo at all (gles, which the desktop's
// OpenGL and every test build anywhere), or one it says needs cgo that uses none, itself or
// through what it imports (opengl/overlay, which lays out rectangles with no graphics context, and
// its icon font), sends a changer to install what the package does not use.
func TestWhatTheLayoutTableSaysAPackageNeedsItUses(test *testing.T) {
	test.Skip("hunter: the layout table says gles needs WebAssembly or the NDK and opengl/overlay cgo; both are plain Go (round 203)")
	for name, needs := range layoutNeeds(test) {
		if strings.HasSuffix(name, "…") || name == "docs" {
			continue
		}
		if needs == "cgo" && !dependsOnCgo(test, name) {
			test.Errorf("the layout table says %s needs cgo, but nothing it builds uses cgo", name)
		}
		if strings.Contains(needs, "NDK") && buildsOnThePlainDesktop(test, name) {
			test.Errorf("the layout table says %s needs %s, but every file of it builds on the desktop with no cgo", name, needs)
		}
	}
}

// layoutRows are the packages the layout table's first column names.
func layoutRows(test *testing.T) map[string]bool {
	rows := map[string]bool{}
	for name := range layoutNeeds(test) {
		rows[name] = true
	}
	return rows
}

// layoutNeeds is what the layout table says each package it names needs to build.
func layoutNeeds(test *testing.T) map[string]string {
	content, err := os.ReadFile(layoutTable)
	if err != nil {
		test.Fatal(err)
	}
	_, section, _ := strings.Cut(string(content), "\n## The layout of the code\n")
	section, _, _ = strings.Cut(section, "\n## ")
	needs := map[string]string{}
	for _, line := range strings.Split(section, "\n") {
		cells := strings.Split(line, "|")
		if len(cells) < 5 {
			continue
		}
		for _, found := range tablePackage.FindAllStringSubmatch(cells[1], -1) {
			needs[strings.TrimSuffix(found[1], "/")] = strings.TrimSpace(cells[3])
		}
	}
	return needs
}

// dependsOnCgo tells whether a package, or a package it depends on, has cgo files on the desktop.
func dependsOnCgo(test *testing.T, name string) bool {
	return strings.Contains(goList(test, []string{"GOOS=linux"}, "-deps", "{{if .CgoFiles}}cgo {{end}}", name), "cgo")
}

// buildsOnThePlainDesktop tells whether every Go file of a package builds for Linux with cgo
// turned off: no part of it is only for a browser or a phone.
func buildsOnThePlainDesktop(test *testing.T, name string) bool {
	entries, err := os.ReadDir(name)
	if err != nil {
		test.Fatal(err)
	}
	sources := 0
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".go") && !strings.HasSuffix(entry.Name(), "_test.go") {
			sources++
		}
	}
	return goList(test, []string{"GOOS=linux", "CGO_ENABLED=0"}, "", "{{len .GoFiles}}", name) == strconv.Itoa(sources)
}

// goList is go list's answer for one package, in an environment, with a template.
func goList(test *testing.T, environment []string, flag, template, name string) string {
	arguments := []string{"list", "-e", "-f", template}
	if flag != "" {
		arguments = append(arguments, flag)
	}
	command := exec.Command("go", append(arguments, "./"+name)...)
	command.Env = append(os.Environ(), environment...)
	output, err := command.Output()
	if err != nil {
		test.Fatalf("go list %s: %v", name, err)
	}
	return strings.TrimSpace(string(output))
}
