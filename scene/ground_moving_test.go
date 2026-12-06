package scene

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// islandAndRaft is a scene with a detailed walkable island and a raft over it, as a program that
// moves the raft every frame has.
func islandAndRaft() (*Scene, *Node) {
	world, raft := raftScene()
	island := &Node{Mesh: bumpyGround(60)}
	world.Nodes = append([]*Node{island}, raft)
	return world, raft
}

// A raft moving every frame is found where it goes, and the island's index is not built again
// with it: only the raft's own part is, so a frame costs the raft's triangles, not the island's.
func TestARaftMovingEveryFrameKeepsTheIslandsIndex(test *testing.T) {
	world, raft := islandAndRaft()
	world.GroundHeight(5, 5)
	raft.Transform = graphics.Translate(graphics.Vector{0, 10, 0})
	world.GroundHeight(5, 5) // the raft's first move takes it out of the island's index
	island := world.ground
	for frame := range 10 {
		offset := float32(frame)
		raft.Transform = graphics.Translate(graphics.Vector{offset, 10, 0})
		height, found := world.GroundHeight(offset+5, 5)
		if !found || height != 11 {
			test.Fatalf("at frame %d the raft is at %v (%v), want 11", frame, height, found)
		}
	}
	if world.ground != island {
		test.Error("the island's index was built again while only the raft moved")
	}
	if height, _ := world.GroundHeight(30, 30); height >= 10 {
		test.Errorf("the island at (30, 30) is %v high: the raft's old place is still ground", height)
	}
}

// A walkable node whose matrix holds a NaN (a position worked out from nothing) has no ground,
// and asking again does not build the index again: NaN is not equal to itself, which made every
// question rebuild it.
func TestANotANumberMatrixDoesNotRebuildTheGroundAtEveryQuestion(test *testing.T) {
	world, raft := islandAndRaft()
	notANumber := float32(math.NaN())
	raft.Transform = graphics.Translate(graphics.Vector{notANumber, 0, 0})
	world.GroundHeight(5, 5)
	built := world.ground
	for range 3 {
		world.GroundHeight(5, 5)
	}
	if world.ground != built {
		test.Error("the index was built again with nothing changed")
	}
	if built.placed[1].part != nil {
		test.Error("the raft's part was built again with nothing changed")
	}
}
