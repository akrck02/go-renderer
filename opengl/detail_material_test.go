package opengl

import (
	"testing"

	"github.com/akrck02/go-renderer/gles"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// unlitSquare is a square over the floor's middle in one unlit colour.
func unlitSquare(name string, colour graphics.Vector) *scene.Mesh {
	return &scene.Mesh{Name: name, Positions: []float32{-2, 1, -2, -2, 1, 2, 2, 1, 2, 2, 1, -2},
		Normals: []float32{0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0}, Indices: []uint32{0, 1, 2, 0, 2, 3},
		Material: &scene.Material{Kind: scene.UnlitKind, BaseColor: colour, DoubleSided: true}}
}

// A mesh's detail levels are meshes of their own, each with its material: a glTF file names other
// meshes as a mesh's simpler versions (extras.detail), and the loader keeps their materials (a
// far tree as a card with a picture, say). The planner hands the renderers the base mesh's
// material with the level it chose, so a simpler version is drawn in its finer version's
// material. A red square whose simpler version, always chosen here, is blue shows blue.
func TestADetailLevelIsDrawnWithItsOwnMaterial(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	desktop, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	desktop.Shadows.Enabled = false
	portable, err := gles.NewSceneRenderer(newDesktopFunctions(), overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	draws := map[string]func(*scene.Scene, viewpoint.Lens){
		"opengl": func(world *scene.Scene, lens viewpoint.Lens) {
			desktop.Draw(world, lens, lightTestSide, lightTestSide, 0)
		},
		"gles": func(world *scene.Scene, lens viewpoint.Lens) {
			portable.Draw(world, lens, lightTestSide, lightTestSide)
		},
	}
	for renderer, draw := range draws {
		fine := unlitSquare("fine", graphics.Vector{1, 0, 0, 1})
		const alwaysSimpler = 100 // screen heights: the square always looks smaller than this
		fine.Details = []scene.DetailLevel{{Mesh: unlitSquare("simple", graphics.Vector{0, 0, 1, 1}), ScreenSize: alwaysSimpler}}
		world, lens := nightGround()
		world.Nodes = append(world.Nodes, &scene.Node{Name: "square", Transform: graphics.Identity(), Mesh: fine})
		draw(world, lens)
		if shown := middlePixel(); shown[2] == 0 || shown[0] != 0 {
			test.Errorf("%s: the simpler version shows %v, not its own blue", renderer, shown)
		}
	}
}

// An instanced node's cells each choose their level, so its command carries the finer version's
// material, and each batch of one level is drawn in that level's own: a red square's instance,
// whose simpler version, always chosen here, is blue, shows blue as a single square does.
func TestAnInstancedDetailLevelIsDrawnWithItsOwnMaterial(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	desktop, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	desktop.Shadows.Enabled = false
	portable, err := gles.NewSceneRenderer(newDesktopFunctions(), overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	draws := map[string]func(*scene.Scene, viewpoint.Lens){
		"opengl": func(world *scene.Scene, lens viewpoint.Lens) {
			desktop.Draw(world, lens, lightTestSide, lightTestSide, 0)
		},
		"gles": func(world *scene.Scene, lens viewpoint.Lens) {
			portable.Draw(world, lens, lightTestSide, lightTestSide)
		},
	}
	for renderer, draw := range draws {
		fine := unlitSquare("fine", graphics.Vector{1, 0, 0, 1})
		const alwaysSimpler = 100 // screen heights: the square always looks smaller than this
		fine.Details = []scene.DetailLevel{{Mesh: unlitSquare("simple", graphics.Vector{0, 0, 1, 1}), ScreenSize: alwaysSimpler}}
		world, lens := nightGround()
		world.Nodes = append(world.Nodes, &scene.Node{Name: "squares", Transform: graphics.Identity(), Mesh: fine,
			Instances: &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity()}}})
		draw(world, lens)
		if shown := middlePixel(); shown[2] == 0 || shown[0] != 0 {
			test.Errorf("%s: the instance's simpler version shows %v, not its own blue", renderer, shown)
		}
	}
}
