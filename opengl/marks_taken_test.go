package opengl

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// A frame takes every change mark of what it draws (scene's contract, scene.UntakenMarks): a
// mark left would make every later frame upload the mesh, or prepare the instances, again.
func TestAFrameTakesEveryMarkOfWhatItDraws(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	renderer, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	world, lens := nightGround()
	post := &scene.Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, Indices: []uint32{0, 1, 2}}
	posts := &scene.Instances{}
	for index := range 3 {
		posts.Transforms = append(posts.Transforms, graphics.Translate(graphics.Vector{float32(index*2 - 2), 0, 0, 0}))
	}
	world.Nodes = append(world.Nodes, &scene.Node{Name: "posts", Mesh: post, Instances: posts})
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	world.Nodes[0].Mesh.Dirty = true
	posts.Changed = append(posts.Changed, 1)
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	if untaken := world.UntakenMarks(); len(untaken) != 0 {
		test.Errorf("after a frame that drew them: %q", untaken)
	}
}
