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

// mutantsTheTestsMissInRound256 change what circlemask's masks look like while their tests,
// and the overlay's, look only at a mask's centre and corners: a disc drawn half a pixel small
// (its fill parts from a ring of the same radius, a pill's border) and a shadow that fades in a
// straight line rather than smoothly.
var mutantsTheTestsMissInRound256 = []mutant{
	{"a disc's anti-aliased edge lies on its radius, so it covers the area of its circle",
		"internal/circlemask/circlemask.go",
		"return clampToUnit(float64(radius) - distance + 0.5) })",
		"return clampToUnit(float64(radius) - distance) })"},
	{"a shadow fades out smoothly (smoothStep), not in a straight line",
		"internal/circlemask/circlemask.go",
		"return amount * amount * (3 - 2*amount)",
		"return amount"},
}

// circlemask's discs and shadows keep their shape.
func TestEveryMutantOfRound256FailsItsPackagesTests(test *testing.T) {
	test.Skip("hunter: circlemask's tests look at a disc's centre and corners and a shadow's order, so a disc half a pixel small and a shadow that fades linearly pass them, and the overlay's (round 256)")
	checkEveryMutantIsCaught(test, mutantsTheTestsMissInRound256)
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
