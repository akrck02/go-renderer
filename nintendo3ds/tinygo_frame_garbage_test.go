package nintendo3ds

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// madeOnceOrOnGrowth are the places in this package where TinyGo puts something on the heap, none
// of them on a frame that only draws again: each runs when something is made, uploaded, or grows
// past what it had. Each is held by what it allocates, not by its function, so a new allocation in
// a function listed here (bakedFor runs at every draw of every mesh) is told too, and must be
// shown not to run every frame before it is added.
var madeOnceOrOnGrowth = []allowedHeapSite{
	{heapSite{"nintendo3ds/bake.go", "gammaTable", "table"}, "the table is made once, when the program starts"},
	{heapSite{"nintendo3ds/bake.go", "gammaTable", "table"}, "the table is made once, when the program starts"},
	{heapSite{"nintendo3ds/bake.go", "grownTo", "make([]Element, size)"}, "a buffer grows, once, to the largest mesh"},
	{heapSite{"nintendo3ds/flat.go", "NewFlatRenderer", "FlatRenderer{…}"}, "made once"},
	{heapSite{"nintendo3ds/light_layout.go", "lightDiscs", "make([]byte, discTextureSide * discTextureSide)"}, "the discs' texture is made once, with the 2D lights"},
	{heapSite{"nintendo3ds/lights.go", "writeLights", "make([]float32, cornersPerLight)"}, "a list's room for one light's corners is made once"},
	{heapSite{"nintendo3ds/meshes_on_gpu.go", "bakedFor", "bakedMesh{…}"}, "a mesh's bakes are kept the first frame it is drawn"},
	{heapSite{"nintendo3ds/meshes_on_gpu.go", "uploadPieces", "meshOnGPU{}"}, "a mesh is uploaded the first frame it is drawn, or after it changed"},
	{heapSite{"nintendo3ds/meshes_on_gpu.go", "uploadShaded", "shadedMesh{…}"}, "a mesh is uploaded the first frame it is drawn, or after it changed"},
	{heapSite{"nintendo3ds/meshes_on_gpu.go", "wholeForest", "mergedForest{…}"}, "a forest is merged the first frame it is drawn"},
	{heapSite{"nintendo3ds/meshes_on_gpu.go", "wholeForest", "scene.Mesh{}"}, "a forest is merged the first frame it is drawn"},
	{heapSite{"nintendo3ds/nintendo3ds.go", "OpenScreen", "Screen{…}"}, "made once"},
	{heapSite{"nintendo3ds/scene.go", "NewSceneRenderer", "SceneRenderer{…}"}, "made once"},
	{heapSite{"nintendo3ds/scene_textures.go", "newTextureStore", "textureStore{…}"}, "made once"},
	{heapSite{"nintendo3ds/scene_textures.go", "upload", "surfaceTexture{…}"}, "a texture is uploaded the first frame it is drawn, or after it changed"},
	{heapSite{"nintendo3ds/second_screen.go", "OpenSecondScreen", "SecondScreen{…}"}, "made once"},
	{heapSite{"nintendo3ds/shader.go", "LoadShader", "Shader{}"}, "made once"},
	{heapSite{"nintendo3ds/shader.go", "NewVertexBuffer", "VertexBuffer{…}"}, "made once"},
	{heapSite{"nintendo3ds/split.go", "splitForShortIndices", "[]meshPiece{…}"}, "a mesh is cut as it is uploaded"},
	{heapSite{"nintendo3ds/split.go", "splitForShortIndices", "[]meshPiece{…}"}, "a mesh is cut as it is uploaded"},
	{heapSite{"nintendo3ds/split.go", "splitForShortIndices", "make([]meshPiece, len(shared))"}, "a mesh is cut as it is uploaded"},
	{heapSite{"nintendo3ds/split.go", "splitForShortIndices", "make([]uint32, vertexCount)"}, "a mesh is cut as it is uploaded"},
	{heapSite{"nintendo3ds/texture_encoding.go", "tileForPICA", "make([]byte, size * size)"}, "a texture's buffer grows, once, to the largest texture"},
	{heapSite{"nintendo3ds/texture_encoding.go", "tileRGBAForPICA", "make([]byte, size * size * 4)"}, "the pictures' buffer grows, once, to the largest atlas"},
}

// The allocation tests run on the computer's Go, whose escape analysis is not TinyGo's: a local
// that Go keeps on the stack, TinyGo may put on the heap (a 2D light's corners did, once for each
// light of each frame). This asks TinyGo itself where it allocates in this package, building every
// 3DS program and the one that calls every export with -print-allocs, and holds each place to one
// that runs only when something is made or grows. It needs TinyGo with the nintendo3ds target
// and devkitPro, as the CI's 3DS job has; elsewhere it is skipped.
func TestThisPackageMakesGarbageOnlyWhereSomethingIsMadeOrGrowsUnderTinyGo(test *testing.T) {
	tinygo, err := exec.LookPath("tinygo")
	if err != nil {
		test.Skip("TinyGo is not on the PATH: the CI's 3DS job runs this test")
	}
	checkHeapSites(test, tinygo, []string{"nintendo3ds"}, madeOnceOrOnGrowth)
}

// frameAllocation is an allocation put where a frame runs, in a copy of the module: after anchor,
// the first time it comes after the function's declaration in file.
type frameAllocation struct {
	name, file, function, anchor, allocation string
}

// An allocation added where a frame runs could slip by the TinyGo test in two ways: inside a
// function that is allowed to allocate once but runs every frame (bakedFor looks a mesh's bake up
// at every draw of every mesh, and only allocates the first time), and in what no program of cmd
// calls (Controls.Apply feeds the input at every frame of a program that reads it). The test holds
// each allocation by what it allocates, and builds the program that calls every export, so each
// is put in a copy of the module, whose test must then fail.
func TestAnAllocationAddedWhereAFrameRunsIsToldUnderTinyGo(test *testing.T) {
	if _, err := exec.LookPath("tinygo"); err != nil {
		test.Skip("TinyGo is not on the PATH: the CI's 3DS job runs this test")
	}
	added := []frameAllocation{
		{"in the lookup of a listed function", "meshes_on_gpu.go", "func (meshes *meshesOnGPU) bakedFor(",
			"\tbaked.lastDrawn = meshes.frames\n",
			"\tframeList := make([]int, meshes.frames%8+1)\n\tframeList[0] = meshes.frames\n\tbaked.lastDrawn = frameList[meshes.frames%len(frameList)]\n"},
		{"in a per-frame function no program calls", "controls.go", "func (controls *Controls) Apply(",
			"\tchanged := reading.Held ^ controls.previous.Held\n",
			"\tframeList := make([]float32, int(changed)%8+1)\n\tframeList[0] = controls.touchX\n\tcontrols.touchX = frameList[int(changed)%len(frameList)]\n"},
	}
	for _, allocation := range added {
		module := copyOfTheModule(test)
		path := filepath.Join(module, "nintendo3ds", allocation.file)
		source, err := os.ReadFile(path)
		if err != nil {
			test.Fatal(err)
		}
		declared := strings.Index(string(source), allocation.function)
		at := strings.Index(string(source)[max(declared, 0):], allocation.anchor)
		if declared < 0 || at < 0 {
			test.Fatalf("%s: %s or its anchor is not in %s", allocation.name, allocation.function, allocation.file)
		}
		at += declared + len(allocation.anchor)
		changed := string(source[:at]) + allocation.allocation + string(source[at:])
		if err := os.WriteFile(path, []byte(changed), 0o600); err != nil {
			test.Fatal(err)
		}
		command := exec.Command("go", "test", "-count=1", "-run", "^TestThisPackageMakesGarbageOnlyWhereSomethingIsMadeOrGrowsUnderTinyGo$", "./nintendo3ds")
		command.Dir = module
		printed, err := command.CombinedOutput()
		if err == nil || !strings.Contains(string(printed), "nintendo3ds/"+allocation.file) {
			test.Errorf("an allocation %s (%s) was not told by the TinyGo test:\n%s", allocation.name, allocation.function, printed)
		}
	}
}

// copyOfTheModule copies the module this package is in, without its history, to a folder of its
// own, and gives the folder.
func copyOfTheModule(test *testing.T) string {
	root, err := filepath.Abs("..")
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
