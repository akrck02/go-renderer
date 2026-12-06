package main

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// referencePage is how docs/5-reference/generate.py lists a package it writes a page for.
var referencePage = regexp.MustCompile(`\("([^"]+)", "[^"]+\.md"`)

// The reference begins "Every public package, type and function": a program's author looks there
// for what a package offers, so every package another module can import (none under internal/,
// none a command) has its page, on whichever build it is made for.
func TestEveryPublicPackageHasAPageInTheReference(test *testing.T) {
	test.Skip("hunter: the reference says it holds every public package, but generate.py writes no page for nintendo3ds, openxr, opengl/overlay/lucide, android/java and android/callmain (severity 1, pre-existing)")
	script, err := os.ReadFile("docs/5-reference/generate.py")
	if err != nil {
		test.Fatal(err)
	}
	var paged []string
	for _, listed := range referencePage.FindAllStringSubmatch(string(script), -1) {
		paged = append(paged, listed[1])
	}
	for name := range modulePackages(test) {
		if isPublic(name) && !slices.Contains(paged, name) {
			test.Errorf("%s is public but has no page in the reference", name)
		}
	}
}

// isPublic tells whether another module can import a package of this one: not the root command,
// nor a command, nor one under an internal folder.
func isPublic(name string) bool {
	return name != "." && !strings.HasPrefix(name, "cmd/") && !strings.HasPrefix(name, "internal/") &&
		!strings.Contains(name, "/internal/")
}
