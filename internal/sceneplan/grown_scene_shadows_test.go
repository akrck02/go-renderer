package sceneplan

import (
	"testing"

	"github.com/akrck02/go-renderer/camera"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// shadowHalfSize is the half-width of the region a frame's shadow map covers, in world units.
func shadowHalfSize(frame Frame) float32 { return 1 / frame.Shadow.Region.LightProjection[0] }

// A program often builds its scene as it goes: a first node, then the ground, then more as the
// player walks or the editor adds them, into the same scene. The shadow region is sized from the
// scene's size, so it must follow the scene as it grows; sized once from a lone 2-unit cube, a
// 1,000-unit valley added later is shadowed only in the cube's 1.5 units.
func TestTheShadowRegionGrowsWithNodesAddedToTheScene(test *testing.T) {
	test.Skip("hunter: measureScene keeps a scene's size by its pointer, so nodes added to the same scene never widen the shadow region (severity 2, pre-existing)")
	const valleySide = 1000
	farAbove := camera.Lens{Position: graphics.Vector{0, 300, 300, 1}, Target: graphics.Vector{0, 0, 0, 1},
		Up: graphics.Vector{0, 1, 0, 0}, Near: 0.5, Far: 5000}
	world := scene.New()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: cube(2)}}
	planner := NewPlanner(MergingStore{})
	planner.Plan(world, farAbove, 800, 600, DefaultShadowSettings())
	world.Nodes = append(world.Nodes, &scene.Node{Transform: graphics.Identity(), Mesh: cube(valleySide)})
	grown := shadowHalfSize(planner.Plan(world, farAbove, 800, 600, DefaultShadowSettings()))
	fresh := shadowHalfSize(NewPlanner(MergingStore{}).Plan(world, farAbove, 800, 600, DefaultShadowSettings()))
	if grown != fresh {
		test.Errorf("after the valley was added the shadows cover %v units each way; planned afresh, %v", grown, fresh)
	}
}
