package viewer

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// Hunter q, round 107: the guides' whole programs are found by guidePrograms, which takes the Go
// blocks that start with "package main". A program can start otherwise and still be whole: with
// its doc comment ("// Command clock draws …", as Go programs do and lesson 5 of the tutorial
// does), with a build constraint, or inside a list, indented. guidePrograms would leave such a
// program out without a word, and its floor of two would not notice a third.

// wholeProgramBlock is a fenced Go block, at any indent, with a "package main" line anywhere in it.
var wholeProgramBlock = regexp.MustCompile("(?sm)^[ \t]*```go[^\n]*\n(?:[^`]|`[^`]|``[^`])*?^[ \t]*package main\\b")

// Every Go block of the guides with a "package main" line is one of the programs the tutorial's
// build test builds: a program the scan cannot see would be left broken unseen.
func TestEveryWholeProgramOfTheGuidesIsBuilt(test *testing.T) {
	pages, err := filepath.Glob("../docs/4-guides/*.md")
	if err != nil {
		test.Fatal(err)
	}
	whole := 0
	for _, page := range pages {
		content, err := os.ReadFile(page)
		if err != nil {
			test.Fatal(err)
		}
		whole += len(wholeProgramBlock.FindAll(content, -1))
	}
	if built := len(guidePrograms(test)); built != whole {
		test.Errorf("the guides hold %d whole programs and the build test builds %d", whole, built)
	}
}
