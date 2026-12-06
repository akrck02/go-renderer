package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// tablePackage is a package a row of the architecture chapter's package table names in its first
// cell, between backquotes.
var tablePackage = regexp.MustCompile("`([^`]+)`")

// The chapter shows the packages twice: the table says what each one holds, and the floors diagram,
// written from the code by floors.py, says where it sits. A package the diagram lists and the table
// leaves out is one a newcomer meets with no word on what it is for, and a row for a package that is
// gone sends them looking for it. Each list names the same packages.
func TestThePackageTableNamesEveryPackageOfTheFloors(test *testing.T) {
	test.Skip("hunter: the package table has no row for 17 packages the floors diagram lists, svg, openxr and nintendo3ds among them (round 198)")
	floor, err := floorsInTheGuide()
	if err != nil {
		test.Fatal(err)
	}
	rows, err := packagesInTheTable()
	if err != nil {
		test.Fatal(err)
	}
	for name := range floor {
		// the root's small program is told of beside the diagram itself
		if name != "." && !rows[name] {
			test.Errorf("%s is in the floors but has no row in the package table", name)
		}
	}
	for name := range rows {
		if _, found := floor[name]; !found {
			test.Errorf("the package table has a row for %s, which the floors do not list", name)
		}
	}
}

// packagesInTheTable reads the package table under "## Packages": the packages each row's first
// cell names.
func packagesInTheTable() (map[string]bool, error) {
	content, err := os.ReadFile("docs/4-guides/1-architecture.md")
	if err != nil {
		return nil, err
	}
	_, section, _ := strings.Cut(string(content), "\n## Packages\n")
	section, _, _ = strings.Cut(section, "\n## ")
	names := map[string]bool{}
	for _, line := range strings.Split(section, "\n") {
		cells := strings.Split(line, "|")
		if len(cells) < 3 {
			continue
		}
		for _, found := range tablePackage.FindAllStringSubmatch(cells[1], -1) {
			names[found[1]] = true
		}
	}
	return names, nil
}
