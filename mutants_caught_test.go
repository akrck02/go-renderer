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

// mutantsTheTestsMissInRound247 are what a mutation sweep of sceneplan, opengl/overlay, draw2d and
// svg found their tests pass with, and changes that make a function that promises it allocates
// nothing allocate: each breaks a promise of the package's doc comments, and every test of the
// package still passes.
var mutantsTheTestsMissInRound247 = []mutant{
	{"firstLevelOfEachKind gives the material of a mesh's finest opaque level",
		"internal/sceneplan/commands.go",
		"case !IsTransparent(material) && opaque == nil:",
		"case !IsTransparent(material) || opaque == nil:"},
	{"a fitted caster holds only for its mesh at the same version",
		"internal/sceneplan/fitted.go",
		"caster.meshVersion != mesh.Version() || caster.instances != instances",
		"caster.meshVersion != mesh.Version() && caster.instances != instances"},
	{"WaveLengthFor is 1 without water",
		"internal/sceneplan/commands.go",
		"if water == nil || water.EffectiveWaveLength() <= 0 {",
		"if water == nil && water.EffectiveWaveLength() <= 0 {"},
	{"IsEmpty tells whether the rectangle covers no area, as one with no width does",
		"draw2d/draw2d.go",
		"return rect.Width <= 0 || rect.Height <= 0",
		"return rect.Width <= 0 && rect.Height <= 0"},
	{"Contains tells whether a point is inside the rectangle",
		"draw2d/draw2d.go",
		"return x >= rect.X && y >= rect.Y",
		"return x >= rect.X || y >= rect.Y"},
	{"the atlas grows instead of starting again only when a picture it let go comes back twice running",
		"opengl/overlay/atlas.go",
		"if cameBack && atlas.cameBackLastTime {",
		"if cameBack || atlas.cameBackLastTime {"},
	{"includeFinite leaves out a point whose x, y or z is not finite",
		"internal/sceneplan/scene_size.go",
		"if isFinite(point[0]) && isFinite(point[1]) && isFinite(point[2]) {",
		"if isFinite(point[0]) || isFinite(point[1]) && isFinite(point[2]) {"},
	{"emojiFirst keeps ☺ and ✔ in a font's outline: only Unicode's emoji by default come first",
		"opengl/overlay/emoji.go",
		"return character >= firstEmojiByDefault && unicode.Is(emojiByDefault, character)",
		"return character >= firstEmojiByDefault || unicode.Is(emojiByDefault, character)"},
	{"a document without a viewBox is its width and height, or else SVG's 300 by 150",
		"svg/document.go",
		"if width <= 0 || height <= 0 {",
		"if width <= 0 && height <= 0 {"},
	{"Take allocates nothing for a frame that passes the same slice back once it is large enough",
		"internal/handles/released.go",
		"into = append(into[:0], released.handles...)",
		"into = append(into[:0:0], released.handles...)"},
	{"GroundHeight's follow walks the scene without allocating while no node moved",
		"scene/ground_placed.go",
		"levels := make([]walkLevel, 0, walkLevelsOnStack)",
		"levels := make([]walkLevel, 0, walkLevelsOnStack+len(scene.Nodes))"},
	{"parseHexadecimal reads its digits without allocating",
		"input/padlayout.go",
		"for index := range len(digits) {",
		"digits = strings.ToLower(digits)\n\tfor index := range len(digits) {"},
}

// The mutants of round 247 are caught too: the sweep of the overlay, draw2d and svg, and the
// doc comments that promise a function allocates nothing.
func TestEveryMutantOfRound247FailsItsPackagesTests(test *testing.T) {
	test.Skip("hunter: twelve documented promises (a mesh's finest opaque level, a changed mesh's caster fitted again, the wave length without water, a scene's size without infinities, an empty rectangle, a point inside one, an atlas growing on a second return, ✔ kept in its font, a document's size without a viewBox, and three functions that promise to allocate nothing) break with every test still passing (round 247)")
	checkEveryMutantIsCaught(test, mutantsTheTestsMissInRound247)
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
