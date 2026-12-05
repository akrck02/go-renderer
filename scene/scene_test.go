package scene

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// square returns a walkable 10 by 10 square at a height, as two triangles.
func square(height float32) *Mesh {
	return &Mesh{
		Positions: []float32{0, height, 0, 10, height, 0, 10, height, 10, 0, height, 10},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
		Ground:    true,
	}
}

func TestGroundHeightIsTheHighestWalkableSurfaceUnderThePoint(test *testing.T) {
	world := New()
	world.Nodes = []*Node{
		{Mesh: square(3), Transform: graphics.Translate(graphics.Vector{5, 0, 0, 0})},
		{Mesh: square(1)},
		{Mesh: square(9), Hidden: true},
		{Mesh: &Mesh{Positions: square(7).Positions, Indices: square(7).Indices}}, // not walkable
	}
	cases := []struct {
		x, z   float32
		height float32
		found  bool
	}{
		{2, 5, 1, true},   // only the first square
		{7, 5, 3, true},   // both squares: the higher one, moved by its node
		{14, 5, 3, true},  // only the moved square
		{-1, 5, 0, false}, // beside every square
		{5, 20, 0, false}, // past every square
	}
	for _, each := range cases {
		height, found := world.GroundHeight(each.x, each.z)
		if found != each.found || (found && height != each.height) {
			test.Errorf("GroundHeight(%v, %v) = %v, %v; want %v, %v", each.x, each.z, height, found, each.height, each.found)
		}
	}
}

func TestGroundHeightSeesChangesOnlyAfterInvalidateGround(test *testing.T) {
	world := New()
	world.Nodes = []*Node{{Mesh: square(1)}}
	if height, _ := world.GroundHeight(5, 5); height != 1 {
		test.Fatalf("height %v, want 1", height)
	}
	world.Nodes[0].Mesh = square(4)
	world.InvalidateGround()
	if height, _ := world.GroundHeight(5, 5); height != 4 {
		test.Fatalf("height %v after InvalidateGround, want 4", height)
	}
}

func TestAnEmptySceneHasNoGround(test *testing.T) {
	if _, found := New().GroundHeight(0, 0); found {
		test.Fatal("an empty scene has ground")
	}
}

func TestBoundsCoverVisibleMeshesAndInstanceOriginsInTheWorld(test *testing.T) {
	world := New()
	world.Nodes = []*Node{
		{Mesh: square(1), Children: []*Node{{Mesh: square(2), Transform: graphics.Translate(graphics.Vector{0, 0, -20, 0})}}},
		{Mesh: square(50), Hidden: true},
		{Mesh: square(0), Instances: &Instances{Transforms: []graphics.Matrix{graphics.Translate(graphics.Vector{30, 5, 0, 0})}}},
	}
	minimum, maximum := world.Bounds()
	if minimum != (graphics.Vector{0, 1, -20, 1}) || maximum != (graphics.Vector{30, 5, 10, 1}) {
		test.Fatalf("bounds %v to %v, want (0, 1, -20) to (30, 5, 10)", minimum, maximum)
	}
}

func TestComputeNormalsPointAwayFromCounterClockwiseFacesAndUpWhenFlat(test *testing.T) {
	mesh := &Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 1, 0, 5, 5, 5, 5, 5, 5, 5, 5, 5}}
	mesh.ComputeNormals()
	want := []float32{0, 0, 1, 0, 0, 1, 0, 0, 1, 0, 1, 0, 0, 1, 0, 0, 1, 0}
	for index := range want {
		if mesh.Normals[index] != want[index] {
			test.Fatalf("normals %v, want %v", mesh.Normals, want)
		}
	}
}

// The built-in textures fade a cell's joints with a step whose high end is below its low end.
func TestSmoothStepGoesDownWhenHighIsBelowLow(test *testing.T) {
	if got := smoothStep(1.0, 0.0, 0.25); got != 0.84375 {
		test.Errorf("smoothStep(1, 0, 0.25) = %v, want 0.84375", got)
	}
	if got := smoothStep[float32](0, 1, 2); got != 1 {
		test.Errorf("smoothStep(0, 1, 2) = %v, want 1: past high stays at its end", got)
	}
}

// A vertex that is not finite (NaN, or infinite) is left out of a mesh's and a scene's bounds,
// which the others decide: one broken vertex must not make every camera framed by them NaN.
func TestVerticesThatAreNotFiniteAreLeftOutOfTheBounds(test *testing.T) {
	infinity := float32(math.Inf(1))
	mesh := &Mesh{Positions: []float32{0, 0, 0, float32(math.NaN()), 5, 0, 10, infinity, 0, 10, 10, 10}}
	minimum, maximum := mesh.Bounds()
	if minimum != (graphics.Vector{0, 0, 0, 1}) || maximum != (graphics.Vector{10, 10, 10, 1}) {
		test.Errorf("the mesh's bounds are %v to %v, want the finite vertices' 0 to 10", minimum, maximum)
	}
	world := New()
	world.Nodes = []*Node{{Transform: graphics.Identity(), Mesh: mesh}}
	if minimum, maximum = world.Bounds(); minimum != (graphics.Vector{0, 0, 0, 1}) || maximum != (graphics.Vector{10, 10, 10, 1}) {
		test.Errorf("the scene's bounds are %v to %v, want the finite vertices' 0 to 10", minimum, maximum)
	}
}
