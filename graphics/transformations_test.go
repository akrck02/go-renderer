package graphics

import (
	"math"
	"testing"
)

// tolerance is how far two float32 results may drift apart and still count as equal.
const tolerance = 1e-4

func approximatelyEqual(first, second float32) bool {
	return math.Abs(float64(first-second)) < tolerance
}

func vectorsApproximatelyEqual(first, second Vector) bool {
	for axis := range first {
		if !approximatelyEqual(first[axis], second[axis]) {
			return false
		}
	}
	return true
}

func TestAMatrixTimesItsInverseIsTheIdentity(test *testing.T) {
	matrix := Translate(Vector{3, -2, 5, 0}).Multiply(RotateY(0.7)).Multiply(Scale(Vector{2, 3, 0.5, 1}))
	inverse, invertible := matrix.Inverse()
	if !invertible {
		test.Fatal("matrix reported singular")
	}
	product := matrix.Multiply(inverse)
	identity := Identity()
	for element := range product {
		if !approximatelyEqual(product[element], identity[element]) {
			test.Fatalf("matrix * inverse != identity at %d: %v", element, product)
		}
	}
}

func TestTheZeroMatrixHasNoInverse(test *testing.T) {
	if _, invertible := (Matrix{}).Inverse(); invertible {
		test.Fatal("zero matrix should be singular")
	}
}

func TestTranslationRotationAndScaleApplyInGLTFOrder(test *testing.T) {
	// 90 degrees around y: +x goes to -z
	halfSquareRoot := float32(math.Sqrt(0.5))
	matrix := FromTranslationRotationScale(Vector{1, 2, 3, 0}, Vector{0, halfSquareRoot, 0, halfSquareRoot}, Vector{2, 2, 2, 0})
	point := matrix.Apply(Vector{1, 0, 0, 1})
	if !vectorsApproximatelyEqual(point, Vector{1, 2, 1, 1}) {
		test.Fatalf("unexpected transform: %v", point)
	}
}

func TestTheOrthographicProjectionMapsItsBoxToTheClipCube(test *testing.T) {
	projection := OrthographicOpenGL(-2, 6, -1, 3, 1, 11)
	nearCorner := projection.Apply(Vector{-2, -1, -1, 1})
	farCorner := projection.Apply(Vector{6, 3, -11, 1})
	if !vectorsApproximatelyEqual(nearCorner, Vector{-1, -1, -1, 1}) {
		test.Fatalf("near corner maps to %v", nearCorner)
	}
	if !vectorsApproximatelyEqual(farCorner, Vector{1, 1, 1, 1}) {
		test.Fatalf("far corner maps to %v", farCorner)
	}
}

func TestTranslateMovesPointsButNotDirections(test *testing.T) {
	matrix := Translate(Vector{1, 2, 3, 0})
	if point := matrix.Apply(Vector{1, 1, 1, 1}); !vectorsApproximatelyEqual(point, Vector{2, 3, 4, 1}) {
		test.Fatalf("point moved to %v", point)
	}
	if direction := matrix.Apply(Vector{1, 1, 1, 0}); !vectorsApproximatelyEqual(direction, Vector{1, 1, 1, 0}) {
		test.Fatalf("direction moved to %v", direction)
	}
}

func TestScaleStretchesEachAxisByItsFactor(test *testing.T) {
	point := Scale(Vector{2, 3, 4, 0}).Apply(Vector{1, 1, 1, 1})
	if !vectorsApproximatelyEqual(point, Vector{2, 3, 4, 1}) {
		test.Fatalf("scaled to %v", point)
	}
}

func TestRotationsTurnAQuarterAroundTheirAxis(test *testing.T) {
	quarter := math.Pi / 2
	cases := []struct {
		name   string
		matrix Matrix
		from   Vector
		want   Vector
	}{
		{"around y, x goes to -z", RotateY(quarter), Vector{1, 0, 0, 1}, Vector{0, 0, -1, 1}},
		{"around x, y goes to z", RotateX(quarter), Vector{0, 1, 0, 1}, Vector{0, 0, 1, 1}},
		{"around z, x goes to y", Rotate(Vector{0, 0, 5, 0}, quarter), Vector{1, 0, 0, 1}, Vector{0, 1, 0, 1}},
	}
	for _, testCase := range cases {
		if got := testCase.matrix.Apply(testCase.from); !vectorsApproximatelyEqual(got, testCase.want) {
			test.Errorf("%s: got %v, want %v", testCase.name, got, testCase.want)
		}
	}
}

func TestMultiplyAppliesTheRightMatrixFirst(test *testing.T) {
	scaleThenMove := Translate(Vector{10, 0, 0, 0}).Multiply(Scale(Vector{2, 2, 2, 0}))
	if point := scaleThenMove.Apply(Vector{1, 0, 0, 1}); !vectorsApproximatelyEqual(point, Vector{12, 0, 0, 1}) {
		test.Fatalf("got %v", point)
	}
}

func TestCrossOfXAndYIsZ(test *testing.T) {
	if got := (Vector{1, 0, 0, 0}).Cross(Vector{0, 1, 0, 0}); got != (Vector{0, 0, 1, 0}) {
		test.Fatalf("got %v", got)
	}
}

func TestNormalizeGivesALengthOfOneAndLeavesZeroAlone(test *testing.T) {
	if got := (Vector{3, 0, 4, 1}).Normalize(); !vectorsApproximatelyEqual(got, Vector{0.6, 0, 0.8, 0}) {
		test.Fatalf("got %v", got)
	}
	if got := (Vector{}).Normalize(); got != (Vector{}) {
		test.Fatalf("zero vector became %v", got)
	}
}

func TestMoveShiftsEveryVertexInPlaceWithoutAllocating(test *testing.T) {
	vertices := []Vector{{0, 0, 0, 1}, {1, 1, 1, 1}}
	allocations := testing.AllocsPerRun(10, func() { Move(vertices, Vector{1, 0, 0, 0}) })
	if allocations != 0 {
		test.Fatalf("Move allocated %v times", allocations)
	}
	if vertices[0][0] != 11 || vertices[1][0] != 12 {
		test.Fatalf("got %v", vertices)
	}
}

func TestLookAtPutsTheTargetStraightAhead(test *testing.T) {
	view := LookAt(Vector{0, 0, 5, 1}, Vector{0, 0, 0, 1}, Vector{0, 1, 0, 0})
	if got := view.Apply(Vector{0, 0, 0, 1}); !vectorsApproximatelyEqual(got, Vector{0, 0, -5, 1}) {
		test.Fatalf("target seen at %v", got)
	}
}

func TestPerspectivesMapTheNearPlaneToEachBackendsDepth(test *testing.T) {
	cases := []struct {
		name       string
		projection Matrix
		nearDepth  float32
	}{
		{"OpenGL", PerspectiveOpenGL(math.Pi/2, 1, 1, 10), -1},
		{"Vulkan", PerspectiveVulkan(math.Pi/2, 1, 1, 10), 0},
		{"Metal", PerspectiveMetal(math.Pi/2, 1, 1, 10), 0},
	}
	for _, testCase := range cases {
		clip := testCase.projection.Apply(Vector{0, 0, -1, 1})
		if depth := clip[2] / clip[3]; !approximatelyEqual(depth, testCase.nearDepth) {
			test.Errorf("%s: near plane at depth %v, want %v", testCase.name, depth, testCase.nearDepth)
		}
	}
}

// A glTF node's rotation is a quaternion; every other turn in the module is built from an axis
// and an angle. Both must turn a point the same way about any axis, or a model loaded from a file
// would face elsewhere than the same model placed in code: FromTranslationRotationScale must be
// Translate × Rotate × Scale, and Rotate about x must be RotateX. Each entry of each matrix is
// checked, so a single sign slipped while two copies of the formula are merged shows here.
func TestANodesQuaternionTurnsAsTheSameAxisAndAngleDo(test *testing.T) {
	const radians = 0.7
	sine, cosine := float32(math.Sin(radians/2)), float32(math.Cos(radians/2))
	translation, scale := Vector{1, -2, 3, 0}, Vector{2, 3, 4, 0}
	for _, axis := range []Vector{{1, 0, 0, 0}, {0, 1, 0, 0}, {0, 0, 1, 0}, Vector{1, 2, -2, 0}.Normalize()} {
		rotation := Vector{axis[0] * sine, axis[1] * sine, axis[2] * sine, cosine}
		got := FromTranslationRotationScale(translation, rotation, scale)
		want := Translate(translation).Multiply(Rotate(axis, radians)).Multiply(Scale(Vector{2, 3, 4, 1}))
		for element := range got {
			if !approximatelyEqual(got[element], want[element]) {
				test.Fatalf("about %v, element %d is %v, want %v", axis, element, got[element], want[element])
			}
		}
		if quaternion := (Quaternion{rotation[0], rotation[1], rotation[2], rotation[3]}).Matrix(); quaternion != FromTranslationRotationScale(Vector{}, rotation, Vector{1, 1, 1, 0}) {
			test.Errorf("about %v, Quaternion.Matrix and FromTranslationRotationScale differ", axis)
		}
	}
	aboutX, rotateX := Rotate(Vector{1, 0, 0, 0}, radians), RotateX(radians)
	for element := range aboutX {
		if !approximatelyEqual(aboutX[element], rotateX[element]) {
			test.Fatalf("Rotate about x differs from RotateX at %d: %v and %v", element, aboutX, rotateX)
		}
	}
}

// Add sums w too: a point plus a direction is a point, and two directions are a direction.
func TestAddingADirectionToAPointGivesAPoint(test *testing.T) {
	if sum := (Vector{1, 1, 1, 0}).Add(Vector{1, 2, 3, 1}); sum != (Vector{2, 3, 4, 1}) {
		test.Errorf("sum = %v, want {2 3 4 1}", sum)
	}
}

// Vulkan's clip space has y pointing down, unlike OpenGL's and Metal's: a point above the line of
// sight lands below the middle of a Vulkan frame.
func TestVulkansPerspectiveTurnsYDown(test *testing.T) {
	above := Vector{0, 1, -5, 1}
	if clip := PerspectiveVulkan(math.Pi/2, 1, 1, 10).Apply(above); !(clip[1] < 0) {
		test.Errorf("Vulkan put a point above the line of sight at y = %v, want below 0", clip[1])
	}
	if clip := PerspectiveOpenGL(math.Pi/2, 1, 1, 10).Apply(above); !(clip[1] > 0) {
		test.Errorf("OpenGL put a point above the line of sight at y = %v, want above 0", clip[1])
	}
}

// productIsIdentity reports whether matrix × inverse is the identity, within tolerance.
func productIsIdentity(matrix, inverse Matrix) bool {
	product, identity := matrix.Multiply(inverse), Identity()
	for element := range product {
		if !approximatelyEqual(product[element], identity[element]) {
			return false
		}
	}
	return true
}

// Matrices that squash space onto a plane exactly (rows that depend on each other, a scale of 0
// turned by rotations) have no inverse.
func TestAMatrixThatSquashesSpaceHasNoInverse(test *testing.T) {
	cases := map[string]Matrix{
		"rows 1 to 9":        {1, 2, 3, 0, 4, 5, 6, 0, 7, 8, 9, 0, 0, 0, 0, 1},
		"a turned flat axis": RotateX(0.3).Multiply(Scale(Vector{1, 0, 1, 1})).Multiply(RotateY(0.7)),
	}
	for name, matrix := range cases {
		if inverse, invertible := matrix.Inverse(); invertible {
			test.Errorf("%s reported invertible, with inverse %v", name, inverse)
		}
	}
}

// The textbook singular matrix with rows 0.1 to 0.9 has a determinant of 0, but in float32 its
// determinant rounds to a few billionths, not 0, and Inverse checks for exactly 0: it says the
// matrix can be undone and gives an "inverse" whose product with it is nowhere near the identity
// (2 where a 1 belongs). Whenever Inverse says true, matrix × inverse is the identity.
func TestAnInverseThatIsGivenUndoesTheMatrixEvenWhenTheDeterminantRounds(test *testing.T) {
	test.Skip("hunter: a singular matrix whose determinant rounds away from 0 is given a wrong inverse (round 328)")
	singular := Matrix{0.1, 0.4, 0.7, 0, 0.2, 0.5, 0.8, 0, 0.3, 0.6, 0.9, 0, 0, 0, 0, 1}
	if inverse, invertible := singular.Inverse(); invertible && !productIsIdentity(singular, inverse) {
		test.Errorf("Inverse said true, and matrix × inverse = %v", singular.Multiply(inverse))
	}
}

// A scale of 1e13 or of 1e-15 is undone by a scale of 1e-13 or 1e15, both well inside float32.
// But Inverse works with the determinant, the product of the three factors: 1e39 overflows to
// infinity and the inverse comes back as zeros with a NaN in the corner, and 1e-45 is barely
// a float32, so the inverse of 1e-15 comes back as 7.1e14. Both are said to be invertible.
func TestTheInverseOfAVeryLargeOrVerySmallScaleUndoesIt(test *testing.T) {
	test.Skip("hunter: the determinant overflows or underflows for scales the inverse could hold (round 328)")
	for _, factor := range []float32{1e13, 1e-15} {
		scale := Scale(Vector{factor, factor, factor, 1})
		inverse, invertible := scale.Inverse()
		if !invertible || !productIsIdentity(scale, inverse) {
			test.Errorf("Scale(%g).Inverse() = %v, %v", factor, invertible, inverse)
		}
	}
}

// A very short direction, as long as its square is still a float32, keeps its way.
func TestNormalizeKeepsTheWayOfAVeryShortDirection(test *testing.T) {
	if got := (Vector{1e-18, 1e-18, 0, 0}).Normalize(); !vectorsApproximatelyEqual(got, Vector{0.70710677, 0.70710677, 0, 0}) {
		test.Fatalf("got %v", got)
	}
}

// Normalize promises that only the zero vector becomes zero, but it squares x, y and z in
// float32: a direction longer than about 1.8e19 squares to infinity and comes back as (0, 0, 0),
// and one shorter than about 1e-19 squares to 0 and comes back as (0, 0, 0) too. Both are
// directions with a way to keep.
func TestNormalizeKeepsTheWayOfVeryLongAndVeryShortDirections(test *testing.T) {
	test.Skip("hunter: directions past about 1.8e19 or under about 1e-19 normalise to zero (round 328)")
	for _, vector := range []Vector{{3e19, 4e19, 0, 0}, {3e-30, 4e-30, 0, 0}} {
		if got := vector.Normalize(); !vectorsApproximatelyEqual(got, Vector{0.6, 0.8, 0, 0}) {
			test.Errorf("%v normalised to %v", vector, got)
		}
	}
}

// An up direction almost along the view (looking down from 10 m with up = +y and the target a
// tenth of a millimetre aside) still gives a view that turns without stretching and puts the
// target straight ahead.
func TestLookAtWithAnUpAlmostAlongTheViewStillLooksAtTheTarget(test *testing.T) {
	target := Vector{1e-4, 0, 0, 1}
	view := LookAt(Vector{0, 10, 0, 1}, target, Vector{0, 1, 0, 0})
	if got := view.Apply(target); !vectorsApproximatelyEqual(got, Vector{0, 0, -10, 1}) {
		test.Fatalf("target seen at %v", got)
	}
	for row := range 3 {
		axis := Vector{view[row], view[4+row], view[8+row], 0}
		if !approximatelyEqual(axis.Dot(axis), 1) {
			test.Errorf("row %d of the view, %v, is not of length 1", row, axis)
		}
	}
}
