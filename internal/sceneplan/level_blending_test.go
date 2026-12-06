package sceneplan

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// treesInARow is enough instances for a row to fill cells of its own (instancesPerCell).
const treesInARow = 2 * instancesPerCell

// nearAndFarRows are two rows of instances across the view of lookingDownMinusZ: one near, drawn
// in full, and one far away, drawn in its simplest version.
func nearAndFarRows(each int) []graphics.Matrix {
	var transforms []graphics.Matrix
	for _, distance := range []float32{10, 2000} {
		for index := range each {
			transforms = append(transforms, graphics.Translate(graphics.Vector{float32(index%8) - 4, 0, -distance - float32(index/8), 0}))
		}
	}
	return transforms
}

// instancesIn counts the instances an instanced node's commands in a list draw.
func instancesIn(planner *Planner, commands []Command, view Viewpoint, node *scene.Node) (count int, found bool) {
	for _, command := range commands {
		if command.Node != node {
			continue
		}
		found = true
		for _, batch := range planner.InstanceBatches(command, view, MainPass) {
			if batch.Handle != nil {
				count += *batch.Handle.(*int)
			}
		}
	}
	return count, found
}

// A forest's far trees drawn as see-through cards, its near ones as solid trees: the cards must
// blend, after the sky and over what is behind them, while the near trees are drawn with what is
// opaque, and cast shadows. The node's instances are one node, so it gets a command for each kind
// of level, each drawing only its own levels' cells.
func TestAnInstancedNodesTransparentLevelsAreDrawnWithTheTransparent(test *testing.T) {
	mesh := cubeWithASimplerVersion()
	mesh.Details[0].Mesh.Material = &scene.Material{Transparent: true, BaseColor: graphics.Vector{1, 1, 1, 0.5}}
	node := &scene.Node{Mesh: mesh, Instances: &scene.Instances{Transforms: nearAndFarRows(treesInARow)}}
	world := scene.New()
	world.Nodes = []*scene.Node{node}
	planner := NewPlanner(countingStore{})
	frame := planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	if count, found := instancesIn(planner, frame.Opaque, frame.View, node); !found || count != treesInARow {
		test.Errorf("the opaque commands draw %d of the node's instances (found %v); want the %d near ones", count, found, treesInARow)
	}
	if count, found := instancesIn(planner, frame.Transparent, frame.View, node); !found || count != treesInARow {
		test.Errorf("the transparent commands draw %d of the node's instances (found %v); want the %d far ones", count, found, treesInARow)
	}
	for _, command := range frame.Transparent {
		if command.Node == node && BlendingOf(command) != BlendAlpha {
			test.Errorf("the far cards are drawn with blending %v", BlendingOf(command))
		}
	}
}

// A node whose levels all blend alike keeps one command, drawing every level.
func TestAnInstancedNodeWhoseLevelsAgreeHasOneCommand(test *testing.T) {
	node := &scene.Node{Mesh: cubeWithASimplerVersion(), Instances: &scene.Instances{Transforms: nearAndFarRows(treesInARow)}}
	world := scene.New()
	world.Nodes = []*scene.Node{node}
	planner := NewPlanner(countingStore{})
	frame := planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	if len(frame.Commands) != 1 {
		test.Fatalf("%d commands for one node", len(frame.Commands))
	}
	if count, _ := instancesIn(planner, frame.Opaque, frame.View, node); count != 2*treesInARow {
		test.Errorf("the node's command draws %d of its %d instances", count, 2*treesInARow)
	}
}
