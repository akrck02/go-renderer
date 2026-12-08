package viewpoint

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// headsetEyes are two eyes of a made-up headset: 64 mm apart at a standing height, each seeing
// more to its own side than towards the nose, as headsets do.
func headsetEyes(head graphics.Quaternion) ([]graphics.Pose, []graphics.FieldOfView) {
	headPosition := graphics.Vector{0.2, 1.6, -0.3, 1}
	eyes := make([]graphics.Pose, 2)
	for index, side := range []float32{-1, 1} {
		offset := head.Rotate(graphics.Vector{side * 0.032, 0, 0, 0})
		eyes[index] = graphics.Pose{Orientation: head, Position: headPosition.Add(offset)}
	}
	fields := []graphics.FieldOfView{
		{LeftRadians: -0.9, RightRadians: 0.75, UpRadians: 0.8, DownRadians: -0.85},
		{LeftRadians: -0.75, RightRadians: 0.9, UpRadians: 0.8, DownRadians: -0.85},
	}
	return eyes, fields
}

func testRig() Rig {
	return Rig{Position: graphics.Vector{10, 0, 5, 1}, YawRadians: 0.6, Scale: 2}
}

func sameSpot(first, second graphics.Vector) bool {
	for axis := range 3 {
		if math.Abs(float64(first[axis]-second[axis])) > 1e-4 {
			return false
		}
	}
	return true
}

func TestAnEyesViewSeesItselfAtTheOrigin(test *testing.T) {
	rig := testRig()
	eyes, _ := headsetEyes(graphics.QuaternionAroundY(0.3))
	for _, eye := range eyes {
		position := rig.EyePosition(eye)
		if seen := rig.EyeView(eye).Apply(position); !sameSpot(seen, graphics.Vector{}) {
			test.Fatalf("the eye seen from itself is at %v, want the origin", seen)
		}
		if placed := rig.Place(eye).Apply(graphics.Vector{0, 0, 0, 1}); !sameSpot(placed, position) {
			test.Fatalf("Place puts the eye at %v, EyePosition at %v", placed, position)
		}
	}
}

func TestTheRigScalesTurnsAndMovesTheRoom(test *testing.T) {
	rig := Rig{Position: graphics.Vector{10, 0, 5, 1}, YawRadians: math.Pi / 2, Scale: 3}
	// a metre ahead in the room (-z), turned a quarter left, is three units towards -x
	ahead := graphics.Pose{Orientation: graphics.IdentityQuaternion(), Position: graphics.Vector{0, 0, -1, 1}}
	if position := rig.EyePosition(ahead); !sameSpot(position, graphics.Vector{7, 0, 5, 1}) {
		test.Fatalf("a metre ahead is at %v, want (7, 0, 5)", position)
	}
	// and it looks the room's way: a point further ahead in the world is straight in front
	inFront := rig.EyeView(ahead).Apply(graphics.Vector{4, 0, 5, 1})
	if !sameSpot(inFront, graphics.Vector{0, 0, -3, 1}) {
		test.Fatalf("a point ahead is seen at %v, want straight in front", inFront)
	}
}

func TestARigOfZeroScaleLeavesAPoseWhereItIs(test *testing.T) {
	pose := graphics.Pose{Orientation: graphics.IdentityQuaternion(), Position: graphics.Vector{1, 2, 3, 1}}
	if position := (Rig{}).EyePosition(pose); !sameSpot(position, pose.Position) {
		test.Fatalf("an empty rig moved the pose to %v", position)
	}
}

func TestTheCoveringLensContainsEveryEyesView(test *testing.T) {
	heads := map[string]graphics.Quaternion{
		"level":       graphics.IdentityQuaternion(),
		"turned":      graphics.QuaternionAroundY(1.1),
		"looking up":  graphics.QuaternionAroundY(-0.4).Multiply(graphics.Quaternion{X: float32(math.Sin(0.35)), W: float32(math.Cos(0.35))}),
		"head tilted": graphics.Quaternion{Z: float32(math.Sin(0.2)), W: float32(math.Cos(0.2))},
	}
	for name, head := range heads {
		eyes, fields := headsetEyes(head)
		checkCoversEveryEye(test, name, eyes, fields)
	}
}

// A headset of more eyes than CoveringLens keeps on the stack (a wide one, with a camera for each
// side) is still covered whole: the eyes past eyesKeptOnStack count too. The two looking furthest
// out come last, so a lens that read only the first eyes would miss them.
func TestTheCoveringLensContainsTheEyesPastTheFourItKeepsOnTheStack(test *testing.T) {
	var eyes []graphics.Pose
	var fields []graphics.FieldOfView
	for _, yawRadians := range []float64{0, 0.1, -0.1, 0.05, -0.3, 0.3} {
		turned, turnedFields := headsetEyes(graphics.QuaternionAroundY(yawRadians))
		eyes, fields = append(eyes, turned[0]), append(fields, turnedFields[0])
	}
	checkCoversEveryEye(test, "six eyes", eyes, fields)
}

// coveringMargin widens the lens so that rounding never leaves out the edge of an eye's picture,
// and it is still there after the lens steps back for the corner nearest its edge: with eyes
// spread far apart (one looking 0.6 radians out, as a wide headset's side camera does), that
// corner would otherwise lie exactly on the edge, and float32 rounding would put it a hair past.
func TestTheCoveringLensKeepsItsMarginForTheCornerItStepsBackFor(test *testing.T) {
	var eyes []graphics.Pose
	var fields []graphics.FieldOfView
	for _, yawRadians := range []float64{0, 0.1, -0.1, 0.05, -0.6, 0.6} {
		turned, turnedFields := headsetEyes(graphics.QuaternionAroundY(yawRadians))
		eyes, fields = append(eyes, turned[0]), append(fields, turnedFields[0])
	}
	checkCoversEveryEye(test, "six eyes 0.6 radians apart", eyes, fields)
}

// Eyes that between them see nearly all around (two pairs turned 0.78 radians apart each way, as
// a rig of side cameras does) make the lens step back kilometres to fit them. Its margin must hold
// however far it steps back: aimed through a unit step from a point thousands of metres out,
// which float32 keeps only to about 5e-4, it turned by more than its margin, and the outermost
// corners fell 4.7e-5 past the edge.
func TestTheCoveringLensKeepsItsMarginWhenItStepsFarBack(test *testing.T) {
	var eyes []graphics.Pose
	var fields []graphics.FieldOfView
	for _, yawRadians := range []float64{-0.78, 0.78} {
		turned, turnedFields := headsetEyes(graphics.QuaternionAroundY(yawRadians))
		eyes, fields = append(eyes, turned...), append(fields, turnedFields...)
	}
	checkCoversEveryEye(test, "two pairs of eyes 0.78 radians apart", eyes, fields)
}

// A world tens of kilometres wide puts the rig far from the origin. There a point one unit from
// the eyes is rounded in float32 by millimetres, which turns a lens aimed through it by more than
// coveringMargin, so the far corners of the eyes' views must still fall inside the lens.
func TestTheCoveringLensKeepsItsMarginFarFromTheOrigin(test *testing.T) {
	rig := Rig{Position: graphics.Vector{50000, 0, 35000, 1}, YawRadians: 0.6, Scale: 2}
	eyes, fields := headsetEyes(graphics.QuaternionAroundY(0.3))
	checkCoversFarCorners(test, rig, eyes, fields)
}

// The headsets guide tells builders of large worlds that the covering lens keeps its margin to
// about 4,000 km from the origin. Further out, float32 rounds a far corner 500 m from the eyes by
// as much as the margin (0.5 m), so not even the corners can be measured against it.
func TestTheCoveringLensKeepsItsMarginFourThousandKilometresFromTheOrigin(test *testing.T) {
	const metres = 4e6
	rig := Rig{Position: graphics.Vector{metres * 0.8, 0, metres * 0.6, 1}, YawRadians: 0.6, Scale: 2}
	eyes, fields := headsetEyes(graphics.QuaternionAroundY(0.3))
	checkCoversFarCorners(test, rig, eyes, fields)
}

// The headsets guide and coveringMargin say that 50 km out float32 rounds a corner 0.1 m from an
// eye by about 4 mm, which is why the near plane cannot keep its margin there: float32 numbers of
// that size are about 4 mm apart.
func TestFloat32NumbersFiftyKilometresOutAreAboutFourMillimetresApart(test *testing.T) {
	const metres = 50000
	step := math.Nextafter32(metres, math.MaxFloat32) - metres
	if step < 0.003 || step > 0.005 {
		test.Fatalf("float32 numbers 50 km out are %v m apart, want about 4 mm", step)
	}
}

// Eyes that see further to one side than the other measure their corners in a view of their own
// before the lens is built. Far from the origin, a view aimed one unit ahead is turned by the
// rounding of that point, and a lopsided view measured turned is narrowed on its wide side, past
// coveringMargin, whichever way the lens itself is aimed.
func TestTheCoveringLensKeepsItsMarginForLopsidedEyesFarFromTheOrigin(test *testing.T) {
	rig := Rig{Position: graphics.Vector{50000, 0, 35000, 1}, YawRadians: 0.6, Scale: 2}
	eyes, fields := headsetEyes(graphics.IdentityQuaternion())
	for index := range fields {
		fields[index].RightRadians = 0.4
	}
	checkCoversFarCorners(test, rig, eyes, fields)
}

// checkCoversFarCorners fails the test when a far corner of an eye's view lies outside the picture
// of the lens CoveringLens plans for the eyes. Only the far corners, and only the picture's edges:
// far from the origin, float32 rounds a corner near the eye by more than the margin, and a far
// corner's clip depth, half a metre inside the far plane, by more than the 4e-7 that leaves.
func checkCoversFarCorners(test *testing.T, rig Rig, eyes []graphics.Pose, fields []graphics.FieldOfView) {
	test.Helper()
	const near, far = 0.1, 500
	covering, aspect := CoveringLens(rig, eyes, fields, near, far)
	coveringView := covering.ProjectionMatrix(float64(aspect)).
		Multiply(graphics.LookAt(covering.Position, covering.Target, covering.Up))
	for index, eye := range eyes {
		eyeToWorld := rig.worldPose(eye).Matrix()
		corners := frustumCorners(fields[index], far, far)
		for _, corner := range corners[:4] {
			clip := coveringView.Apply(eyeToWorld.Apply(corner))
			if limit := clip[3] * 1.00001; clip[3] <= 0 || abs32(clip[0]) > limit || abs32(clip[1]) > limit {
				test.Fatalf("eye %d's far corner is outside the covering lens's picture (clip %v)", index, clip)
			}
		}
	}
}

// checkCoversEveryEye fails the test when a corner of an eye's view, from its near plane to its
// far one, lies outside the lens CoveringLens plans for the eyes.
func checkCoversEveryEye(test *testing.T, name string, eyes []graphics.Pose, fields []graphics.FieldOfView) {
	test.Helper()
	near, far := float32(0.1), float32(500)
	rig := testRig()
	covering, aspect := CoveringLens(rig, eyes, fields, near, far)
	coveringView := covering.ProjectionMatrix(float64(aspect)).
		Multiply(graphics.LookAt(covering.Position, covering.Target, covering.Up))
	for index, eye := range eyes {
		eyeToWorld := rig.worldPose(eye).Matrix()
		for _, distance := range []float32{near, 0.5, 10, far} {
			corners := frustumCorners(fields[index], distance, distance)
			for _, corner := range corners[:4] {
				if clip := coveringView.Apply(eyeToWorld.Apply(corner)); !insideClip(clip) {
					test.Fatalf("%s: eye %d's corner at %v is outside the covering lens (clip %v)", name, index, distance, clip)
				}
			}
		}
	}
}

func TestTheCoveringLensStaysCloseToTheEyes(test *testing.T) {
	rig := testRig()
	eyes, fields := headsetEyes(graphics.IdentityQuaternion())
	covering, aspect := CoveringLens(rig, eyes, fields, 0.1, 500)
	middle := rig.EyePosition(graphics.Pose{Orientation: graphics.IdentityQuaternion(), Position: graphics.Vector{0.2, 1.6, -0.3, 1}})
	step := covering.Position.Add(graphics.Vector{-middle[0], -middle[1], -middle[2], 0})
	// a few centimetres, times the rig's scale of 2
	if length := math.Sqrt(float64(step.Dot(step))); length > 0.2 {
		test.Fatalf("the covering lens is %v units from the middle of the eyes, want a few centimetres", length)
	}
	widest := 2 * math.Atan(math.Tan(0.85)) // the eyes see 0.85 radians down
	if float64(covering.FieldOfViewRadians) > widest*1.01 {
		test.Fatalf("field of view = %v, want about the eyes' %v", covering.FieldOfViewRadians, widest)
	}
	if aspect < 1 || aspect > 2 {
		test.Fatalf("aspect = %v, want a little wider than tall", aspect)
	}
}

func TestACoveringLensWithoutEyesLooksTheRigsWay(test *testing.T) {
	rig := Rig{Position: graphics.Vector{1, 2, 3, 1}}
	lens, aspect := CoveringLens(rig, nil, nil, 0.1, 100)
	looking := lens.Target.Add(graphics.Vector{-lens.Position[0], -lens.Position[1], -lens.Position[2], 0}).Normalize()
	if aspect != 1 || !sameSpot(lens.Position, rig.Position) || !sameSpot(looking, graphics.Vector{0, 0, -1, 0}) {
		test.Fatalf("lens = %+v, aspect %v", lens, aspect)
	}
}

// insideClip tells whether a clip-space point is in the picture and between the clipping planes,
// with a hair of slack for rounding.
func insideClip(clip graphics.Vector) bool {
	limit := clip[3] * 1.00001
	return clip[3] > 0 && abs32(clip[0]) <= limit && abs32(clip[1]) <= limit && abs32(clip[2]) <= limit
}

// CoveringLens plans a headset's frame, so it runs at every frame: the Meta Quest's programs call
// it in their frame callback, after the eyes' poses. Like the rest of the lens's work
// (TestALensesMatricesAndARayToTheGroundAllocateNothing), it allocates nothing for up to
// eyesKeptOnStack eyes: the eyes in the world and their frustums' corners are gathered on the
// stack. Headsets have two eyes; some have four (a narrow and a wide view for each).
func TestPlanningAHeadsetsFrameFromItsEyesAllocatesNothing(test *testing.T) {
	two, twoFields := headsetEyes(graphics.IdentityQuaternion())
	turned, turnedFields := headsetEyes(graphics.QuaternionAroundY(0.2))
	four, fourFields := append(two[:2:2], turned...), append(twoFields[:2:2], turnedFields...)
	rig := Rig{Position: graphics.Vector{0, 0, 0, 1}}
	for _, headset := range []struct {
		eyes   []graphics.Pose
		fields []graphics.FieldOfView
	}{{two, twoFields}, {four, fourFields}} {
		plan := func() { _, _ = CoveringLens(rig, headset.eyes, headset.fields, 0.1, 100) }
		if allocations := testing.AllocsPerRun(100, plan); allocations != 0 {
			test.Errorf("planning a frame from %d eyes allocated %v times", len(headset.eyes), allocations)
		}
	}
}
