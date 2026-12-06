package opengl

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// A program that edits the mesh its instances copy (a field turning from green to gold) marks it
// Dirty, and the GPU's copies must follow, as a plain node's mesh does. Recolouring leaves the
// mesh's box as it was, so nothing about where the instances stand changes.
func TestAnInstancedMeshEditedInPlaceIsDrawnEdited(test *testing.T) {
	test.Skip("hunter: an instanced mesh marked Dirty is not uploaded again while its box stays the same, so a recoloured mesh's instances keep the old colours (severity 2, pre-existing)")
	openTestContext(test, lightTestSide, lightTestSide)
	newRenderer := func() *SceneRenderer {
		renderer, err := NewSceneRenderer(overlay.Fonts{})
		if err != nil {
			test.Fatal(err)
		}
		renderer.Shadows.Enabled = false
		return renderer
	}
	world, lens := nightGround()
	world.Environment.SunDirection = graphics.Vector{0.3, 1, 0.2, 0}.Normalize()
	floor := world.Nodes[0]
	floor.Mesh.Colors = []float32{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1}
	floor.Instances = &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity()}}
	renderer := newRenderer()
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	before := middlePixel()
	for vertex := range 4 {
		copy(floor.Mesh.Colors[4*vertex:], []float32{1, 0, 0, 1}) // white to red
	}
	floor.Mesh.Dirty = true
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	got := middlePixel()
	newRenderer().Draw(world, lens, lightTestSide, lightTestSide, 0)
	if want := middlePixel(); got != want || want == before {
		test.Errorf("the edited instances show %v (before the edit %v); a renderer drawing them afresh shows %v", got, before, want)
	}
}
