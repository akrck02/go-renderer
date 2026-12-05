package sceneplan

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/camera"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 55: the camera's math at its edges.

// A Lens with no Up is seen as one with +y up, as its zero field of view and clipping planes take
// their defaults and as camera.RayThrough already reads it: the view matrix of a zero up is a
// cross product of nothing, every vertex lands on the screen's middle, and the frame is empty
// while a pick through the same Lens finds the ground.
func TestALensWithNoUpIsSeenWithYUp(test *testing.T) {
	test.Skip("hunter: a Lens without Up draws nothing (a view matrix of zero rows), while RayThrough reads it as +y up (severity 2, pre-existing)")
	lens := camera.Lens{Position: graphics.Vector{0, 5, 10, 1}, Target: graphics.Vector{0, 0, 0, 1}}
	withUp := lens
	withUp.Up = graphics.Vector{0, 1, 0, 0}
	if got, want := ComputeCameraMatrices(lens, 400, 300).View, ComputeCameraMatrices(withUp, 400, 300).View; got != want {
		test.Errorf("the view of a Lens with no Up is %v; want %v", got, want)
	}
}

// hasNotANumber tells whether a matrix holds NaN or an infinity, which a GPU cannot draw with.
func hasNotANumber(matrix graphics.Matrix) bool {
	for _, element := range matrix {
		if math.IsNaN(float64(element)) || math.IsInf(float64(element), 0) {
			return true
		}
	}
	return false
}

// A frame planned for a framebuffer of no size (a minimized window) has matrices a GPU can use:
// its aspect of 0 over 1 makes the projection's first element infinite and the view-projection
// NaN, uploaded as they are.
func TestAFrameOfNoSizeHasFiniteMatrices(test *testing.T) {
	test.Skip("hunter: a 0×0 framebuffer gives a projection of +Inf and a view-projection of NaN (severity 1, pre-existing)")
	lens := camera.Lens{Position: graphics.Vector{0, 5, 10, 1}, Up: graphics.Vector{0, 1, 0, 0}}
	matrices := ComputeCameraMatrices(lens, 0, 0)
	if hasNotANumber(matrices.Projection) || hasNotANumber(matrices.ViewProjection) {
		test.Errorf("a 0×0 frame has projection %v and view-projection %v", matrices.Projection, matrices.ViewProjection)
	}
}

// The seabed map of casters with no width along x and z (a pole, a point, ground scaled to 0 as
// it pops in) is fitted to a region a GPU can use: half a width of 0 plus a margin of 1% of 0
// makes an orthographic box with no sides, and its view-projection NaN.
func TestCastersWithNoWidthGiveASeabedRegionOfNumbers(test *testing.T) {
	test.Skip("hunter: seabed casters with no extent along x and z give a NaN seabed view-projection (severity 1, pre-existing)")
	world := scene.New()
	world.Environment.Water = &scene.Water{Size: 100}
	pole := litTriangle()
	pole.Positions = []float32{0, 0, 0, 0, 5, 0, 0, 9, 0}
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: pole}}
	lens := camera.Lens{Position: graphics.Vector{0, 5, 10, 1}, Up: graphics.Vector{0, 1, 0, 0}}
	plan := NewPlanner(MergingStore{}).Plan(world, lens, 400, 300, ShadowSettings{})
	if hasNotANumber(plan.Seabed.Region.ViewProjection) {
		test.Errorf("the seabed region is %v", plan.Seabed.Region.ViewProjection)
	}
}
