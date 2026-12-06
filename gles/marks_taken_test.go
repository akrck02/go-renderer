package gles

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// markedFloor is a floor with a row of instanced posts on it, every part in the camera's view,
// with each change mark a program sets after an edit: a mesh Dirty, instances Changed.
func markedFloor() (*scene.Scene, viewpoint.Lens) {
	floor := &scene.Mesh{Positions: []float32{-10, 0, -10, -10, 0, 10, 10, 0, 10, 10, 0, -10},
		Indices: []uint32{0, 1, 2, 0, 2, 3}, Material: &scene.Material{BaseColor: graphics.Vector{0.5, 0.5, 0.5, 1}}}
	post := &scene.Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, Indices: []uint32{0, 1, 2}}
	posts := &scene.Instances{}
	for index := range 3 {
		posts.Transforms = append(posts.Transforms, graphics.Translate(graphics.Vector{float32(index*2 - 2), 0, 0, 0}))
	}
	world := scene.New()
	world.Nodes = []*scene.Node{{Name: "floor", Mesh: floor}, {Name: "posts", Mesh: post, Instances: posts}}
	lens := viewpoint.Lens{Position: graphics.Vector{0, 12, 0.001, 1}, Target: graphics.Vector{0, 0, 0, 1},
		Up: graphics.Vector{0, 0, -1, 0}, FieldOfViewRadians: 1, Near: 0.1, Far: 100}
	return world, lens
}

// A frame takes every change mark of what it draws (scene's contract, scene.UntakenMarks): a
// mark left would make every later frame upload the mesh, or prepare the instances, again.
func TestAFrameTakesEveryMarkOfWhatItDraws(test *testing.T) {
	renderer, err := NewSceneRenderer(newRecorder(), overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	world, lens := markedFloor()
	renderer.Draw(world, lens, 640, 480)
	world.Nodes[0].Mesh.Dirty = true
	world.Nodes[1].Instances.Changed = append(world.Nodes[1].Instances.Changed, 1)
	renderer.Draw(world, lens, 640, 480)
	if untaken := world.UntakenMarks(); len(untaken) != 0 {
		test.Errorf("after a frame that drew them: %q", untaken)
	}
}
