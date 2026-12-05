package sceneplan

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// drawFromBothPasses plans a frame and chooses the node's batches for the camera and, when
// shadows is true, for the shadow map too, which uses the same view here.
func drawFromBothPasses(planner *Planner, world *scene.Scene, node *scene.Node, shadows bool) {
	frame := planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	for _, command := range frame.Commands {
		if command.Node != node {
			continue
		}
		planner.InstanceBatches(command, frame.View, MainPass)
		if shadows {
			planner.InstanceBatches(command, frame.View, ShadowPass)
		}
	}
}

func inFront(count int) []graphics.Matrix {
	transforms := make([]graphics.Matrix, count)
	for index := range transforms {
		transforms[index] = graphics.Translate(graphics.Vector{float32(index), 0, -10, 0})
	}
	return transforms
}

func TestAChangedInstanceIsNotWrittenPastAStaleShadowBatch(test *testing.T) {
	test.Skip("hunter: after a grid is built again, the shadow pass's stale selection keeps the old grid's cell offsets; a changed instance is rewritten into the old, smaller batch, past its end: MergingStore panics, Metal writes past its buffer (severity 3)")
	instances := &scene.Instances{Transforms: inFront(1)}
	node := &scene.Node{Mesh: cube(2), Instances: instances}
	world := scene.New()
	world.Nodes = []*scene.Node{node}
	planner := NewPlanner(MergingStore{})
	drawFromBothPasses(planner, world, node, true) // shadows on: the shadow batch holds one instance
	instances.Transforms, instances.Dirty = inFront(3), true
	drawFromBothPasses(planner, world, node, false) // shadows off: the grid is built again for three
	instances.MarkChanged(2)
	defer func() {
		if recovered := recover(); recovered != nil {
			test.Fatalf("rewriting the changed instance panicked: %v", recovered)
		}
	}()
	drawFromBothPasses(planner, world, node, false)
}
