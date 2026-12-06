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

// Lesson 1 tells a newcomer what triangles wound the wrong way do, so that a hill that vanishes
// sends them to its index order: "Get it backwards and the surface vanishes: you see the sky
// through your hill. Material.DoubleSided draws both sides, lit alike." (It once said such a
// surface still showed, lit from the wrong side, which stopped being true when opengl and gles
// began to honour DoubleSided.) The renderer must do what the page says.
func TestLessonOnesBackwardsTrianglesShowAsThePageSays(test *testing.T) {
	page, err := os.ReadFile(lessonOne)
	if err != nil {
		test.Fatal(err)
	}
	if !strings.Contains(string(page), "Get it backwards and the\nsurface vanishes") {
		test.Fatal("lesson 1 no longer says a backwards surface vanishes; this test checks that claim")
	}
	openTestContext(test, lightTestSide, lightTestSide)
	renderer, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	renderer.Shadows.Enabled = false
	world, lens := nightGround()
	world.Environment = scene.DefaultEnvironment()
	drawn := func(nodes ...*scene.Node) [4]byte {
		world.Nodes = nodes
		renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
		return middlePixel()
	}
	sky, good := drawn(), drawn(litFloorWound([]uint32{0, 1, 2, 0, 2, 3}))
	backwards := litFloorWound([]uint32{0, 2, 1, 0, 3, 2})
	if shown := drawn(backwards); shown != sky {
		test.Errorf("a single-sided floor wound backwards shows %v; the page says it vanishes, the sky is %v", shown, sky)
	}
	backwards.Mesh.Material.DoubleSided = true
	if shown := drawn(backwards); !closeColours(shown, good) {
		test.Errorf("a double-sided floor wound backwards shows %v; the page says it is lit like the good one, %v", shown, good)
	}
}

// closeColours tells whether two pixels differ by at most a couple of steps in each channel.
func closeColours(first, second [4]byte) bool {
	for channel := range 3 {
		if max(first[channel], second[channel])-min(first[channel], second[channel]) > 2 {
			return false
		}
	}
	return true
}
