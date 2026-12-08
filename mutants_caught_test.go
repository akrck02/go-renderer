package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// mutant is a change to one line of a package that breaks what the package promises: the
// package's own tests must fail with it.
type mutant struct {
	promise, file, line, changed string
}

// mutantsTheTestsMissInRound248 break what CoveringLens promises a headset of more than two eyes:
// its tests give it two, so neither its bound on the stack nor the eyes past it are looked at.
var mutantsTheTestsMissInRound248 = []mutant{
	{"CoveringLens allocates nothing for up to four eyes",
		"viewpoint/rig.go",
		"const eyesKeptOnStack = 4",
		"const eyesKeptOnStack = 2"},
	{"CoveringLens still covers the eyes past the four it keeps on the stack",
		"viewpoint/rig.go",
		"count := min(len(eyes), len(fields))",
		"count := min(len(eyes), len(fields), eyesKeptOnStack)"},
}

// CoveringLens's promises for headsets of four eyes and more are caught too.
func TestEveryMutantOfRound248FailsItsPackagesTests(test *testing.T) {
	test.Skip("hunter: CoveringLens is tested with two eyes only, so its promises for four eyes (no allocation) and for more (all covered) break with every test passing (round 248)")
	checkEveryMutantIsCaught(test, mutantsTheTestsMissInRound248)
}

// mutantsTheTestsMissInRound253 move the line between a wait and an animation's next frame by
// one tick: a frame asked exactly shortestWait ahead is a wait, for Settle as for the loops, and
// no test asks for one.
var mutantsTheTestsMissInRound253 = []mutant{
	{"Settle takes a frame asked exactly shortestWait ahead for a wait, not motion",
		"frameloop/settle.go",
		"if !requested || delay >= shortestWait {",
		"if !requested || delay > shortestWait {"},
	{"a frame asked exactly shortestWait ahead is a wait, owed no time as an animation's",
		"frameloop/clock.go",
		"return asked && delay < shortestWait",
		"return asked && delay <= shortestWait"},
}

// A frame asked exactly shortestWait ahead is a wait on both sides of the line.
func TestEveryMutantOfRound253FailsItsPackagesTests(test *testing.T) {
	test.Skip("hunter: no test asks for a frame exactly shortestWait ahead, so Settle and the loops may both take it for motion with every test passing (round 253)")
	checkEveryMutantIsCaught(test, mutantsTheTestsMissInRound253)
}

// checkEveryMutantIsCaught runs each mutant's package tests with its line changed, and reports
// each mutant they pass with.
func checkEveryMutantIsCaught(test *testing.T, mutants []mutant) {
	for _, broken := range mutants {
		source, err := os.ReadFile(filepath.FromSlash(broken.file))
		if err != nil {
			test.Fatal(err)
		}
		if strings.Count(string(source), broken.line) != 1 {
			test.Fatalf("%s: the line to change is not once in the file", broken.file)
		}
		if !packageTestsPassWith(test, broken.file, strings.Replace(string(source), broken.line, broken.changed, 1)) {
			continue
		}
		test.Errorf("%s: its tests pass when this breaks: %s", filepath.Dir(broken.file), broken.promise)
	}
}

// packageTestsPassWith runs the tests of a file's package with the file's content replaced.
func packageTestsPassWith(test *testing.T, file, content string) bool {
	folder := test.TempDir()
	replacement := filepath.Join(folder, filepath.Base(file))
	if err := os.WriteFile(replacement, []byte(content), 0o600); err != nil {
		test.Fatal(err)
	}
	absolute, err := filepath.Abs(filepath.FromSlash(file))
	if err != nil {
		test.Fatal(err)
	}
	overlay, err := json.Marshal(map[string]map[string]string{"Replace": {absolute: replacement}})
	if err != nil {
		test.Fatal(err)
	}
	overlayPath := filepath.Join(folder, "overlay.json")
	if err := os.WriteFile(overlayPath, overlay, 0o600); err != nil {
		test.Fatal(err)
	}
	// one package at a time, on two processors: the machine is shared
	command := exec.Command("go", "test", "-p", "1", "-count=1", "-overlay="+overlayPath, "./"+filepath.Dir(file))
	command.Env = append(os.Environ(), "GOMAXPROCS=2")
	return command.Run() == nil
}
