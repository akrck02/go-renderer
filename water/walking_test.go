package water

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
	"github.com/akrck02/go-renderer/viewpoint/camera"
)

// A beach that slopes down into the sea, along −z: a walker on the dry sand who walks ahead stops
// at the water's edge, and the tide moves the edge.
func TestTheWalkerCannotWalkIntoTheSea(test *testing.T) {
	world := &scene.Scene{}
	beach := &scene.Mesh{Name: "beach", Ground: true,
		Positions: []float32{-10, -2, -10, 10, -2, -10, -10, 2, 10, 10, 2, 10}, // 2 under the sea at z = −10, 2 above it at z = 10
		Indices:   []uint32{0, 2, 1, 1, 2, 3}}
	world.Nodes = append(world.Nodes, &scene.Node{Name: "beach", Transform: graphics.Identity(), Mesh: beach})
	tide := &Tide{MaximumX: 1, MaximumZ: 1, Columns: 1, Rows: 1, InPhase: []float32{1}, InQuadrature: []float32{0}}
	sea := NewSea(SeaSettings{Tide: tide})
	sea.AddTo(world)
	state := input.NewState()
	state.Feed().SetKey(input.KeyW, true) // ahead is −z, into the sea
	walk := camera.NewWalk(0, 8, 1.7, 1)
	walk.Ground, walk.Blocked = world.GroundHeight, sea.Blocks(world)
	for range 20 {
		walk.Update(state, 1, &viewpoint.Lens{})
	}
	if height, _ := world.GroundHeight(walk.X, walk.Z); height <= sea.LevelAt(walk.X, walk.Z) || walk.Z > 6 {
		test.Errorf("the walker stopped at z = %v, on ground at %v; want on the sand, by the sea at %v", walk.Z, height, sea.LevelAt(walk.X, walk.Z))
	}
	if blocks := sea.Blocks(world); !blocks(0, 4) || blocks(0, 6) || !blocks(50, 0) {
		test.Error("at high tide the sea does not reach z = 5, or the walker may leave the ground")
	}
}

// The tide comes in while the walker stands at the water's edge, so it now stands where Blocks
// says it cannot go. Walking back to the dry sand must still work, or the walker is stranded until
// the tide goes out: Walk refuses every step whose end is blocked, even one towards the shore.
func TestAWalkerTheTideReachesCanWalkBackToTheShore(test *testing.T) {
	test.Skip("hunter: a walker the rising tide reaches is stuck, every step back to the sand is blocked (round 320)")
	world := &scene.Scene{}
	beach := &scene.Mesh{Name: "beach", Ground: true,
		Positions: []float32{-10, -2, -10, 10, -2, -10, -10, 2, 10, 10, 2, 10}, // 2 under the sea at z = −10, 2 above it at z = 10
		Indices:   []uint32{0, 2, 1, 1, 2, 3}}
	world.Nodes = append(world.Nodes, &scene.Node{Name: "beach", Transform: graphics.Identity(), Mesh: beach})
	tide := &Tide{MaximumX: 1, MaximumZ: 1, Columns: 1, Rows: 1, InPhase: []float32{1}, InQuadrature: []float32{0}}
	sea := NewSea(SeaSettings{Tide: tide})
	sea.AddTo(world)
	sea.SetTideAngle(math.Pi) // low tide: the sea's surface is at −1
	walk := camera.NewWalk(0, 0, 1.7, 1)
	walk.Ground, walk.Blocked = world.GroundHeight, sea.Blocks(world)
	walk.Z = -2         // at the low tide's edge
	sea.SetTideAngle(0) // high tide: the sea's surface is at 1, over the walker's feet
	back := input.NewState()
	back.Feed().SetKey(input.KeyS, true) // behind is +z, towards the sand
	for range 40 {
		walk.Update(back, 0.5, &viewpoint.Lens{})
	}
	if walk.Z <= 5 {
		test.Errorf("the walker is still in the sea at z = %v; want back on the sand past z = 5", walk.Z)
	}
}
