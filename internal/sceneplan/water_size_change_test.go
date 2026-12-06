package sceneplan

import (
	"testing"

	"github.com/akrck02/go-renderer/camera"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 89: water whose size changes while a scene plays.

// seaSurfaceHalfWidth is how far the planned sea surface reaches from its middle along x.
func seaSurfaceHalfWidth(test *testing.T, frame Frame) float32 {
	test.Helper()
	for _, command := range frame.Commands {
		if !command.SeaSurface {
			continue
		}
		var reach float32
		positions := command.Node.Mesh.Positions
		for index := 0; index < len(positions); index += 3 {
			reach = max(reach, positions[index])
		}
		return reach
	}
	test.Fatal("the frame has no sea surface")
	return 0
}

// A sea made larger, or smaller, between frames is planned at its new size: the planner makes
// its water grid at the first frame and keeps it, so a sea grown from 100 to 1,000 units stays
// 100 across and ends 50 units from the camera.
func TestASeaResizedBetweenFramesIsPlannedAtItsNewSize(test *testing.T) {
	test.Skip("hunter: waterCommand makes the water grid once, at the first frame's Water.Size, and never again: a sea grown from 100 to 1000 units between frames stays 100 across (severity 2, pre-existing)")
	world := scene.New()
	world.Environment.Water = &scene.Water{Level: 0, Size: 100}
	lens := camera.Lens{Position: graphics.Vector{0, 10, 10, 1}, Up: graphics.Vector{0, 1, 0, 0}, Near: 0.1, Far: 2000}
	planner := NewPlanner(MergingStore{})
	for _, size := range []float32{100, 1000, 40} {
		world.Environment.Water.Size = size
		if reach := seaSurfaceHalfWidth(test, planner.Plan(world, lens, 640, 480, ShadowSettings{})); reach != size/2 {
			test.Errorf("a sea %v across is planned reaching %v from its middle, want %v", size, reach, size/2)
		}
	}
}
