package scene

import (
	"math"
	"math/rand"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// walkableHeights measures the lowest and highest corner of every visible walkable mesh, one by
// one: what GroundHeights must say, however its index follows the scene.
func walkableHeights(world *Scene) (lowest, highest float32) {
	lowest, highest = float32(math.Inf(1)), float32(math.Inf(-1))
	world.Walk(func(node *Node, matrix graphics.Matrix) {
		if !isGroundSource(node) {
			return
		}
		for index := uint32(0); int(index) < node.Mesh.VertexCount(); index++ {
			height := matrix.Apply(node.Mesh.Vertex(index))[1]
			lowest, highest = min(lowest, height), max(highest, height)
		}
	})
	return lowest, highest
}

// A search for the ground along a ray covers the ground's heights, so they must follow the
// scene: a raft carried up and down, the island hidden and shown again.
func TestTheGroundsHeightsFollowWhatMovesAndHides(test *testing.T) {
	const steps = 300
	random := rand.New(rand.NewSource(1))
	world, raft := islandAndRaft()
	island := world.Nodes[0]
	for step := 0; step < steps; step++ {
		switch random.Intn(3) {
		case 0:
			raft.Transform = graphics.Translate(graphics.Vector{random.Float32() * 20, random.Float32()*60 - 30, 0})
		case 1:
			island.Hidden = !island.Hidden
		case 2:
			raft.Hidden = !raft.Hidden
		}
		lowest, highest, found := world.GroundHeights()
		wantLowest, wantHighest := walkableHeights(world)
		if found != (wantLowest <= wantHighest) || found && (lowest != wantLowest || highest != wantHighest) {
			test.Fatalf("step %d: the ground's heights are %v to %v (%v), want %v to %v", step, lowest, highest, found, wantLowest, wantHighest)
		}
	}
}
