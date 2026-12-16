package sceneplan

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

func TestFrustumKeepsWhatTheCameraSees(test *testing.T) {
	projection := graphics.PerspectiveOpenGL(0.8, 1, 0.1, 100)
	view := graphics.LookAt(graphics.Vector{0, 0, 0, 1}, graphics.Vector{0, 0, -1, 1}, graphics.Vector{0, 1, 0, 0})
	volume := frustumFromMatrix(projection.Multiply(view))
	ahead := box{graphics.Vector{-1, -1, -11, 1}, graphics.Vector{1, 1, -9, 1}}
	behind := box{graphics.Vector{-1, -1, 9, 1}, graphics.Vector{1, 1, 11, 1}}
	beyond := box{graphics.Vector{-1, -1, -300, 1}, graphics.Vector{1, 1, -200, 1}}
	aside := box{graphics.Vector{50, -1, -11, 1}, graphics.Vector{52, 1, -9, 1}}
	if !volume.containsBox(ahead) {
		test.Errorf("a box ahead should be visible")
	}
	for name, hidden := range map[string]box{"behind": behind, "beyond the far plane": beyond, "aside": aside} {
		if volume.containsBox(hidden) {
			test.Errorf("a box %s should be culled", name)
		}
	}
}

func TestABoxMeasuresItsDistanceAndFollowsATransform(test *testing.T) {
	unit := box{graphics.Vector{0, 0, 0, 1}, graphics.Vector{1, 1, 1, 1}}
	if unit.distanceTo(graphics.Vector{0.5, 0.5, 0.5, 1}) != 0 || unit.distanceTo(graphics.Vector{4, 0.5, 0.5, 1}) != 3 {
		test.Errorf("wrong distance to box")
	}
	moved := unit.transformed(graphics.Translate(graphics.Vector{10, 2, 0, 0}), 2)
	if moved.minimum[0] != 10 || moved.minimum[1] != 4 || moved.maximum[1] != 6 {
		test.Errorf("wrong transformed box %+v", moved)
	}
}

func TestAMovedPointIsWhereTheFullMatrixPutsIt(test *testing.T) {
	matrix := graphics.FromTranslationRotationScale(graphics.Vector{3, -1, 2, 0}, graphics.Vector{0, 0.38268343, 0, 0.9238795}, graphics.Vector{2, 3, 4, 0})
	point := graphics.Vector{1, 2, 3, 1}
	if moved, full := movedPoint(matrix, point), matrix.Apply(point); moved != full {
		test.Fatalf("moved %v, the full matrix gives %v", moved, full)
	}
}

// sameFloat tells whether two floats are the same value, NaN equal to NaN and -0 apart from 0.
func sameFloat(first, second float32) bool {
	return math.Float32bits(first) == math.Float32bits(second) || (first != first && second != second)
}

// NaN, negative zero and finite points grow a box, and measure distances to it, as before.
func TestABoxGrowsAsMathMinAndMaxWouldOnNaNAndNegativeZero(test *testing.T) {
	negativeZero := float32(math.Copysign(0, -1))
	checkBoxesAgainstMath(test, []float32{0, negativeZero, 1, -1, float32(math.NaN())})
}

// An infinite point and a NaN one: math.Max(+Inf, NaN) is +Inf, and math.Min(-Inf, NaN) is
// -Inf (math checks the infinity first), but the built-in max and min, which the box uses, give
// NaN. The box keeps the built-ins' answer on purpose: a mesh with a NaN or infinite vertex
// already has no box worth culling by, so which of the two it reports changes nothing drawn, and
// the built-ins are what every other edge here agrees with.
func TestABoxWithAnInfiniteCornerMeetingANaNPointBecomesNaN(test *testing.T) {
	infinity, notANumber := float32(math.Inf(1)), float32(math.NaN())
	bounds := emptyBox()
	bounds.include(graphics.Vector{infinity, -infinity, 0, 1})
	bounds.include(graphics.Vector{notANumber, notANumber, 0, 1})
	if !math.IsNaN(float64(bounds.maximum[0])) || !math.IsNaN(float64(bounds.minimum[1])) {
		test.Errorf("a box of an infinite corner and a NaN point spans %v to %v; want NaN where the infinity met it",
			bounds.minimum, bounds.maximum)
	}
}

// checkBoxesAgainstMath grows a box from every pair of the values, and measures the distance to
// it, comparing with what math.Min and math.Max give.
func checkBoxesAgainstMath(test *testing.T, points []float32) {
	test.Helper()
	for _, first := range points {
		for _, second := range points {
			bounds := emptyBox()
			bounds.include(graphics.Vector{first, first, first, 1})
			bounds.include(graphics.Vector{second, second, second, 1})
			wantLow := float32(math.Min(math.Min(math.Inf(1), float64(first)), float64(second)))
			wantHigh := float32(math.Max(math.Max(math.Inf(-1), float64(first)), float64(second)))
			if !sameFloat(bounds.minimum[0], wantLow) || !sameFloat(bounds.maximum[0], wantHigh) {
				test.Errorf("a box of %v and %v spans %v to %v, want %v to %v", first, second,
					bounds.minimum[0], bounds.maximum[0], wantLow, wantHigh)
			}
			point := graphics.Vector{second, 0, 0, 1}
			outside := math.Max(float64(bounds.minimum[0]-point[0]), math.Max(0, float64(point[0]-bounds.maximum[0])))
			want := float32(math.Sqrt(outside*outside + squaredOutside(bounds, 1) + squaredOutside(bounds, 2)))
			if got := bounds.distanceTo(point); !sameFloat(got, want) {
				test.Errorf("the box of %v and %v is %v from %v, want %v", first, second, got, point, want)
			}
		}
	}
}

// squaredOutside is how far the origin lies outside a box along an axis, squared, as math.Max gave it.
func squaredOutside(bounds box, axis int) float64 {
	outside := math.Max(float64(bounds.minimum[axis]), math.Max(0, float64(-bounds.maximum[axis])))
	return outside * outside
}

// A mesh drawn every other frame is asked for in every generation, so it is never measured again.
func TestAMeshDrawnEveryOtherFrameKeepsItsBox(test *testing.T) {
	mesh := litTriangle()
	world := scene.New()
	planner := NewPlanner(MergingStore{})
	node := &scene.Node{Transform: graphics.Identity(), Mesh: mesh}
	for frame := range 4 * framesBetweenSweeps {
		world.Nodes = nil
		if frame%2 == 0 {
			world.Nodes = []*scene.Node{node}
		}
		planAndDraw(planner, world)
		if _, found := planner.meshBoxes.boxes[mesh]; frame > 0 && !found {
			test.Fatalf("frame %d: the box of a mesh drawn every other frame was forgotten", frame)
		}
	}
}

// A mesh changed and marked Dirty is measured again by both renderers' planners: the first
// renderer plans and uploads it, taking the mark, before the second plans, which must not cull it with the
// box it had.
func TestAMeshMarkedDirtyIsMeasuredAgainByBothRenderersPlans(test *testing.T) {
	mesh := &scene.Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, Indices: []uint32{0, 1, 2}}
	first, second := NewPlanner(MergingStore{}), NewPlanner(MergingStore{})
	first.meshBoxes.of(mesh)
	second.meshBoxes.of(mesh)
	mesh.Positions[3], mesh.Dirty = 300, true // the program stretches the mesh
	first.meshBoxes.of(mesh)                  // the first renderer plans
	mesh.TakeChanges()                        // and uploads it, as gles, opengl and the 3DS do
	if grown := second.meshBoxes.of(mesh); grown.maximum[0] != 300 {
		test.Errorf("the second planner's box reaches x = %v, want 300", grown.maximum[0])
	}
}
