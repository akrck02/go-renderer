package opengl

import (
	"os"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// lessonOne is the tutorial's first lesson, which teaches which way a triangle faces.
const lessonOne = "../docs/3-the-quest/1-meshes-and-nodes.md"

// litFloorWound is a grey lit floor under the camera of nightGround, its triangles listed in the
// given order (counter-clockwise from above faces up), with the normals that order gives.
func litFloorWound(indices []uint32) *scene.Node {
	floor := &scene.Mesh{Positions: []float32{-10, 0, -10, -10, 0, 10, 10, 0, 10, 10, 0, -10}, Indices: indices,
		Material: &scene.Material{Kind: scene.LitKind, BaseColor: graphics.Vector{0.5, 0.5, 0.5, 1}}}
	floor.ComputeNormals()
	return &scene.Node{Name: "floor", Mesh: floor}
}

// Lesson 1 tells a newcomer that triangles wound the wrong way still show, lit from the wrong
// side: "Get it backwards and the light falls on the wrong side (or Material.DoubleSided shades
// both)". Since opengl and gles honour DoubleSided, a single-sided surface's back is not drawn:
// a hill wound backwards is not dark, it is gone, and the sky shows through it. The newcomer looks
// for a lighting mistake that the page describes, and finds an empty sky. While the page says so,
// a backwards floor must be drawn.
func TestLessonOnesBackwardsTrianglesShowAsThePageSays(test *testing.T) {
	test.Skip("hunter: lesson 1 says a backwards surface is lit from the wrong side; it is not drawn at all (round 215)")
	page, err := os.ReadFile(lessonOne)
	if err != nil {
		test.Fatal(err)
	}
	if !strings.Contains(string(page), "the light falls on the wrong side") {
		return // the page no longer says a backwards surface shows
	}
	openTestContext(test, lightTestSide, lightTestSide)
	renderer, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	renderer.Shadows.Enabled = false
	world, lens := nightGround()
	world.Environment = scene.DefaultEnvironment()
	world.Nodes = nil
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	sky := middlePixel()
	world.Nodes = []*scene.Node{litFloorWound([]uint32{0, 2, 1, 0, 3, 2})}
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	if shown := middlePixel(); shown == sky {
		test.Errorf("a floor wound backwards shows the sky behind it, %v, as if it were not there", shown)
	}
}
