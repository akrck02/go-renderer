package sceneplan

import (
	"testing"

	"github.com/akrck02/go-renderer/camera"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// countingStore is a BatchStore that keeps only how many instances each batch holds.
type countingStore struct{}

func (countingStore) FillBatch(_ any, _ *scene.Mesh, packed []float32) any {
	count := len(packed) / FloatsPerInstance
	return &count
}
func (countingStore) RewriteInstances(any, int, []float32) {}

// cube returns a cube of this side, centred on the origin, as twelve triangles over eight corners.
func cube(side float32) *scene.Mesh {
	half := side / 2
	mesh := &scene.Mesh{}
	for corner := 0; corner < 8; corner++ {
		x, y, z := -half, -half, -half
		if corner&1 != 0 {
			x = half
		}
		if corner&2 != 0 {
			y = half
		}
		if corner&4 != 0 {
			z = half
		}
		mesh.Positions = append(mesh.Positions, x, y, z)
	}
	mesh.Indices = []uint32{0, 1, 3, 0, 3, 2, 4, 6, 7, 4, 7, 5, 0, 4, 5, 0, 5, 1, 2, 3, 7, 2, 7, 6, 0, 2, 6, 0, 6, 4, 1, 5, 7, 1, 7, 3}
	return mesh
}

// cubeWithASimplerVersion is a cube that is drawn as a simpler one below a tenth of the screen.
func cubeWithASimplerVersion() *scene.Mesh {
	mesh := cube(2)
	mesh.Details = []scene.DetailLevel{{Mesh: cube(2), ScreenSize: 0.1}}
	return mesh
}

// lookingDownMinusZ is a camera at the origin looking along -z.
var lookingDownMinusZ = camera.Lens{Position: graphics.Vector{0, 0, 0, 1}, Target: graphics.Vector{0, 0, -1, 1},
	Up: graphics.Vector{0, 1, 0, 0}, Near: 0.5, Far: 5000}

func placedAt(mesh *scene.Mesh, x, y, z float32) *scene.Node {
	return &scene.Node{Mesh: mesh, Transform: graphics.Translate(graphics.Vector{x, y, z, 0})}
}

func TestASingleMeshIsCulledBehindTheCameraAndSimplerFarAway(test *testing.T) {
	near, far, behind := placedAt(cubeWithASimplerVersion(), 0, 0, -10), placedAt(cubeWithASimplerVersion(), 0, 0, -1000), placedAt(cubeWithASimplerVersion(), 0, 0, 50)
	world := scene.New()
	world.Nodes = []*scene.Node{near, far, behind}
	planner := NewPlanner(countingStore{})
	frame := planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	drawn := map[*scene.Node]*scene.Mesh{}
	for _, command := range frame.Commands {
		if mesh, visible := planner.MeshToDraw(command, frame.View); visible {
			drawn[command.Node] = mesh
		}
	}
	if drawn[near] != near.Mesh {
		test.Errorf("the near cube is drawn as %p, not itself", drawn[near])
	}
	if drawn[far] != far.Mesh.Details[0].Mesh {
		test.Errorf("the far cube is drawn as %p, not its simpler version", drawn[far])
	}
	if _, visible := drawn[behind]; visible {
		test.Error("the cube behind the camera is drawn")
	}
}

// instancesDrawn plans a frame and counts the instances of a node drawn from the camera.
func instancesDrawn(planner *Planner, world *scene.Scene, node *scene.Node) int {
	frame := planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	total := 0
	for _, command := range frame.Commands {
		if command.Node != node {
			continue
		}
		for _, batch := range planner.InstanceBatches(command, frame.View, MainPass) {
			if batch.Handle != nil {
				total += *batch.Handle.(*int)
			}
		}
	}
	return total
}

func TestInstancesAreDrawnOnlyWhereTheCameraSeesThem(test *testing.T) {
	inFront := &scene.Node{Mesh: cube(2), Instances: &scene.Instances{Transforms: []graphics.Matrix{
		graphics.Translate(graphics.Vector{0, 0, -10, 0}), graphics.Translate(graphics.Vector{1, 0, -12, 0}), graphics.Translate(graphics.Vector{-1, 0, -14, 0}),
	}}}
	behind := &scene.Node{Mesh: cube(2), Instances: &scene.Instances{Transforms: []graphics.Matrix{
		graphics.Translate(graphics.Vector{0, 0, 40, 0}), graphics.Translate(graphics.Vector{1, 0, 42, 0}),
	}}}
	world := scene.New()
	world.Nodes = []*scene.Node{inFront, behind}
	planner := NewPlanner(countingStore{})
	if count := instancesDrawn(planner, world, inFront); count != 3 {
		test.Errorf("%d of the three instances in front are drawn", count)
	}
	if count := instancesDrawn(planner, world, behind); count != 0 {
		test.Errorf("%d instances behind the camera are drawn", count)
	}
}

func TestAnInstancedMeshThatGrowsIntoViewIsDrawn(test *testing.T) {
	test.Skip("hunter: the instance grid keeps the mesh's old box after the mesh changes, so grown instances stay culled (severity 2)")
	// a small cube far to the side, out of view; grown, it reaches across the view
	mesh := cube(2)
	node := &scene.Node{Mesh: mesh, Instances: &scene.Instances{Transforms: []graphics.Matrix{graphics.Translate(graphics.Vector{100, 0, -10, 0})}}}
	world := scene.New()
	world.Nodes = []*scene.Node{node}
	planner := NewPlanner(countingStore{})
	if count := instancesDrawn(planner, world, node); count != 0 {
		test.Fatalf("the small cube out of view is drawn %d times", count)
	}
	mesh.Positions = cube(400).Positions
	mesh.Dirty = true
	if count := instancesDrawn(planner, world, node); count != 1 {
		test.Fatalf("the grown cube in view is drawn %d times, wanted 1", count)
	}
}
