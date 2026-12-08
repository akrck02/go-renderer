package nintendo3ds

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// madeOnceOrOnGrowth are the places in this package where TinyGo puts something on the heap, none
// of them on a frame that only draws again: each runs when something is made, uploaded, or grows
// past what it had. Each is held by what it allocates, not by its function, so a new allocation in
// a function listed here (bakedFor runs at every draw of every mesh) is told too, and must be
// shown not to run every frame before it is added.
var madeOnceOrOnGrowth = []allowedHeapSite{
	{heapSite{"platform/nintendo3ds/bake.go", "gammaTable", "table"}, "the table is made once, when the program starts"},
	{heapSite{"platform/nintendo3ds/bake.go", "gammaTable", "table"}, "the table is made once, when the program starts"},
	{heapSite{"platform/nintendo3ds/bake.go", "grownTo", "make([]Element, size)"}, "a buffer grows, once, to the largest mesh"},
	{heapSite{"platform/nintendo3ds/flat.go", "NewFlatRenderer", "FlatRenderer{…}"}, "made once"},
	{heapSite{"platform/nintendo3ds/light_layout.go", "lightDiscs", "make([]byte, discTextureSide * discTextureSide)"}, "the discs' texture is made once, with the 2D lights"},
	{heapSite{"platform/nintendo3ds/lights.go", "writeLights", "make([]float32, cornersPerLight)"}, "a list's room for one light's corners is made once"},
	{heapSite{"platform/nintendo3ds/meshes_on_gpu.go", "bakedFor", "bakedMesh{…}"}, "a mesh's bakes are kept the first frame it is drawn"},
	{heapSite{"platform/nintendo3ds/meshes_on_gpu.go", "uploadPieces", "meshOnGPU{}"}, "a mesh is uploaded the first frame it is drawn, or after it changed"},
	{heapSite{"platform/nintendo3ds/meshes_on_gpu.go", "uploadShaded", "shadedMesh{…}"}, "a mesh is uploaded the first frame it is drawn, or after it changed"},
	{heapSite{"platform/nintendo3ds/meshes_on_gpu.go", "wholeForest", "mergedForest{…}"}, "a forest is merged the first frame it is drawn"},
	{heapSite{"platform/nintendo3ds/meshes_on_gpu.go", "wholeForest", "scene.Mesh{}"}, "a forest is merged the first frame it is drawn"},
	{heapSite{"platform/nintendo3ds/nintendo3ds.go", "OpenScreen", "Screen{…}"}, "made once"},
	{heapSite{"platform/nintendo3ds/scene.go", "NewSceneRenderer", "SceneRenderer{…}"}, "made once"},
	{heapSite{"platform/nintendo3ds/scene_textures.go", "newTextureStore", "textureStore{…}"}, "made once"},
	{heapSite{"platform/nintendo3ds/scene_textures.go", "upload", "surfaceTexture{…}"}, "a texture is uploaded the first frame it is drawn, or after it changed"},
	{heapSite{"platform/nintendo3ds/second_screen.go", "OpenSecondScreen", "SecondScreen{…}"}, "made once"},
	{heapSite{"platform/nintendo3ds/shader.go", "LoadShader", "Shader{}"}, "made once"},
	{heapSite{"platform/nintendo3ds/shader.go", "NewVertexBuffer", "VertexBuffer{…}"}, "made once"},
	{heapSite{"platform/nintendo3ds/split.go", "splitForShortIndices", "[]meshPiece{…}"}, "a mesh is cut as it is uploaded"},
	{heapSite{"platform/nintendo3ds/split.go", "splitForShortIndices", "[]meshPiece{…}"}, "a mesh is cut as it is uploaded"},
	{heapSite{"platform/nintendo3ds/split.go", "splitForShortIndices", "make([]meshPiece, len(shared))"}, "a mesh is cut as it is uploaded"},
	{heapSite{"platform/nintendo3ds/split.go", "splitForShortIndices", "make([]uint32, vertexCount)"}, "a mesh is cut as it is uploaded"},
	{heapSite{"platform/nintendo3ds/texture_encoding.go", "tileForPICA", "make([]byte, size * size)"}, "a texture's buffer grows, once, to the largest texture"},
	{heapSite{"platform/nintendo3ds/texture_encoding.go", "tileRGBAForPICA", "make([]byte, size * size * 4)"}, "the pictures' buffer grows, once, to the largest atlas"},
}

// The allocation tests run on the computer's Go, whose escape analysis is not TinyGo's: a local
// that Go keeps on the stack, TinyGo may put on the heap (a 2D light's corners did, once for each
// light of each frame). This asks TinyGo itself where it allocates in this package, building every
// 3DS program and the one that calls every export with -print-allocs, and holds each place to one
// that runs only when something is made or grows. It needs TinyGo with the nintendo3ds target
// and devkitPro, as the CI's 3DS job has; elsewhere it is skipped.
func TestThisPackageMakesGarbageOnlyWhereSomethingIsMadeOrGrowsUnderTinyGo(test *testing.T) {
	tinygo := tinyGoOrSkip(test)
	checkHeapSites(test, tinygo, []string{"platform/nintendo3ds"}, madeOnceOrOnGrowth)
}

// frameAllocation is an allocation put where a frame runs, in a copy of the module: in file, from
// the module's root, after anchor (or before it), with what the TinyGo tests must then tell.
type frameAllocation struct {
	name, file, anchor, allocation string
	before                         bool
	told                           string
}

// addedWhereAFrameRuns are the allocations the hunter tests add, all in one copy of the module, so
// TinyGo builds the programs once for all of them, not once for each.
var addedWhereAFrameRuns = []frameAllocation{
	{name: "bakedFor", file: "platform/nintendo3ds/meshes_on_gpu.go", anchor: "\tbaked.lastDrawn = meshes.frames\n",
		allocation: "\tframeList := make([]int, meshes.frames%8+1)\n\tframeList[0] = meshes.frames\n\tbaked.lastDrawn = frameList[meshes.frames%len(frameList)]\n",
		told:       "in bakedFor (platform/nintendo3ds/meshes_on_gpu.go)"},
	{name: "Apply", file: "platform/nintendo3ds/controls.go", anchor: "\tchanged := reading.Held ^ controls.previous.Held\n",
		allocation: "\tframeList := make([]float32, int(changed)%8+1)\n\tframeList[0] = controls.touchX\n\tcontrols.touchX = frameList[int(changed)%len(frameList)]\n",
		told:       "in Apply (platform/nintendo3ds/controls.go)"},
	{name: "face", file: "overlay/fonts.go", anchor: "func (loaded *fonts) face(name faceName, size int) font.Face {\n\tkey := faceKey{name, size}\n",
		allocation: "\tframeSizes := make([]int, size%8+1)\n\tframeSizes[0] = size\n\tkey.size = frameSizes[size%len(frameSizes)]\n",
		told:       "in face (overlay/fonts.go)"},
	// before the lookup, so the character it looks up is the one made
	{name: "faceFor", file: "overlay/fonts.go", anchor: "\tif _, found := face.GlyphAdvance(character); found || name == iconFace {\n",
		allocation: "\tframeCharacters := make([]rune, int(character)%8+1)\n\tframeCharacters[0] = character\n\tcharacter = frameCharacters[int(character)%len(frameCharacters)]\n",
		before:     true, told: "in faceFor (overlay/fonts.go)"},
}

// told is what the TinyGo tests say of a copy of the module with every allocation of
// addedWhereAFrameRuns in it, worked out by the first hunter test that asks.
var told struct {
	once    sync.Once
	printed string
}

// toldOfTheAddedAllocations runs the TinyGo tests of nintendo3ds and the overlay on a copy of the
// module with the allocations added, and gives what they print.
func toldOfTheAddedAllocations(test *testing.T) string {
	told.once.Do(func() {
		module := copyOfTheModule(test)
		for _, allocation := range addedWhereAFrameRuns {
			addAllocation(test, module, allocation)
		}
		command := exec.Command("go", "test", "-count=1", "-run",
			"^(TestThisPackageMakesGarbageOnlyWhereSomethingIsMadeOrGrowsUnderTinyGo|TestTheOverlayMakesGarbageOnlyWhereSomethingIsMadeOrGrowsUnderTinyGo)$", "./platform/nintendo3ds")
		command.Dir = module
		printed, _ := command.CombinedOutput() // it must fail: what it prints says how
		told.printed = string(printed)
	})
	return told.printed
}

// addAllocation writes an allocation into a file of a copy of the module.
func addAllocation(test *testing.T, module string, allocation frameAllocation) {
	path := filepath.Join(module, allocation.file)
	source, err := os.ReadFile(path)
	if err != nil {
		test.Fatal(err)
	}
	if strings.Count(string(source), allocation.anchor) != 1 {
		test.Fatalf("%s: its anchor is not once in %s", allocation.name, allocation.file)
	}
	added := allocation.anchor + allocation.allocation
	if allocation.before {
		added = allocation.allocation + allocation.anchor
	}
	changed := strings.Replace(string(source), allocation.anchor, added, 1)
	if err := os.WriteFile(path, []byte(changed), 0o600); err != nil {
		test.Fatal(err)
	}
}

// checkTold fails for each named allocation the TinyGo tests did not tell.
func checkTold(test *testing.T, names ...string) {
	printed := toldOfTheAddedAllocations(test)
	for _, allocation := range addedWhereAFrameRuns {
		if slices.Contains(names, allocation.name) && !strings.Contains(printed, allocation.told) {
			test.Errorf("an allocation added to %s was not told by the TinyGo tests:\n%s", allocation.name, printed)
		}
	}
}

// An allocation added where a frame runs could slip by the TinyGo test in two ways: inside a
// function that is allowed to allocate once but runs every frame (bakedFor looks a mesh's bake up
// at every draw of every mesh, and only allocates the first time), and in what no program of cmd
// calls (Controls.Apply feeds the input at every frame of a program that reads it). The test holds
// each allocation by what it allocates, and builds the program that calls every export, so each,
// put in a copy of the module, must be told.
func TestAnAllocationAddedWhereAFrameRunsIsToldUnderTinyGo(test *testing.T) {
	tinyGoOrSkip(test)
	checkTold(test, "bakedFor", "Apply")
}

// copyOfTheModule copies the module this package is in, without its history, to a folder of its
// own, and gives the folder.
func copyOfTheModule(test *testing.T) string {
	root, err := filepath.Abs(moduleRoot)
	if err != nil {
		test.Fatal(err)
	}
	copied := test.TempDir()
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, _ := filepath.Rel(root, path) // path is inside root: WalkDir gives no other
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(copied, relative), 0o700)
		}
		if !entry.Type().IsRegular() {
			return nil // a link or a device is no part of the source
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(copied, relative), content, 0o600)
	})
	if err != nil {
		test.Fatal(err)
	}
	return copied
}
