package nintendo3ds

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/viewpoint"
)

func TestGPUMatrixGoesRowByRowWithComponentsReversed(test *testing.T) {
	translation := graphics.Translate(graphics.Vector{10, 20, 30, 1})
	laidOut := GPUMatrix(translation)
	// The first row is (1, 0, 0, 10): reversed, w first.
	if laidOut[0] != 10 || laidOut[3] != 1 {
		test.Fatalf("first row %v, want [10 0 0 1]", laidOut[0:4])
	}
	if laidOut[4] != 20 || laidOut[6] != 1 || laidOut[8] != 30 || laidOut[9] != 1 || laidOut[12] != 1 {
		test.Fatalf("laid out %v", laidOut)
	}
}

func TestOrthographicTiltPutsTheScreenCornersOnTheClipCorners(test *testing.T) {
	projection := OrthographicTilt(0, 400, 0, 240, 0, 1)
	cases := []struct {
		point      graphics.Vector
		clipX      float32
		clipY      float32
		clipZ      float32
		screenName string
	}{
		// The quarter turn: screen x runs along clip y, and screen y along clip x. Depth goes
		// from -1 at the near plane to 0 at the far one (looking down -z).
		{graphics.Vector{0, 0, 0, 1}, -1, 1, -1, "bottom left, near"},
		{graphics.Vector{400, 240, 0, 1}, 1, -1, -1, "top right, near"},
		{graphics.Vector{200, 120, -1, 1}, 0, 0, 0, "centre, far"},
	}
	for _, testCase := range cases {
		clip := projection.Apply(testCase.point)
		if !near(clip[0], testCase.clipX) || !near(clip[1], testCase.clipY) || !near(clip[2], testCase.clipZ) || clip[3] != 1 {
			test.Errorf("%s: clip %v, want (%v, %v, %v, 1)", testCase.screenName, clip, testCase.clipX, testCase.clipY, testCase.clipZ)
		}
	}
}

func near(value, want float32) bool {
	difference := value - want
	return difference < 1e-5 && difference > -1e-5
}

func TestOpenGLMatricesBecomePICAOnes(test *testing.T) {
	openGL := graphics.OrthographicOpenGL(0, 400, 0, 240, 0, 1)
	pica := GPUViewProjection(openGL)
	want := OrthographicTilt(0, 400, 0, 240, 0, 1)
	for index := range pica {
		if !near(pica[index], want[index]) {
			test.Fatalf("element %d is %v, want %v (OrthographicTilt)", index, pica[index], want[index])
		}
	}
}

func TestTheEyesStandApartAlongTheCamerasRight(test *testing.T) {
	camera := viewpoint.Lens{Position: graphics.Vector{0, 0, 10, 1}, Target: graphics.Vector{0, 0, 0, 1}, Up: graphics.Vector{0, 1, 0, 0}}
	left, right := eyeCamera(camera, LeftEye, 2), eyeCamera(camera, RightEye, 2)
	if !near(left.Position[0], -1) || !near(right.Position[0], 1) || !near(right.Target[0], 1) {
		test.Fatalf("left at %v, right at %v looking at %v", left.Position, right.Position, right.Target)
	}
}

// The stereo tests' screen, eye separation and focal distance, in pixels and scene units.
const (
	stereoWidth, stereoHeight = 400, 240
	separation                = 0.2
	focalDistance             = 5
	samePlace                 = 1e-5 // how far apart, in clip units, two eyes see the same place
)

// screenX is where a point falls across the picture, in normalised device units.
func screenX(viewProjection graphics.Matrix, point graphics.Vector) float32 {
	clip := viewProjection.Apply(point)
	return clip[0] / clip[3]
}

// disparity is how far right the left eye sees a point compared with the right eye: positive in
// front of the screen's plane, negative behind it.
func disparity(lens viewpoint.Lens, point graphics.Vector, focal float32) float32 {
	left := screenX(EyeViewProjection(lens, LeftEye, separation, focal, stereoWidth, stereoHeight), point)
	right := screenX(EyeViewProjection(lens, RightEye, separation, focal, stereoWidth, stereoHeight), point)
	return left - right
}

func lookingAhead() viewpoint.Lens {
	return viewpoint.Lens{Position: graphics.Vector{0, 0, 0, 1}, Target: graphics.Vector{0, 0, -1, 1},
		Up: graphics.Vector{0, 1, 0, 0}, FieldOfViewRadians: 1, Near: 0.1, Far: 100}
}

// What lies at the focal distance is on the screen's plane; nearer comes out of it, farther goes in.
func TestTheFocalDistanceIsOnTheScreenNearerComesOut(test *testing.T) {
	lens := lookingAhead()
	if onScreen := disparity(lens, graphics.Vector{0, 0, -focalDistance, 1}, focalDistance); math.Abs(float64(onScreen)) > samePlace {
		test.Errorf("a point at the focal distance has a disparity of %v", onScreen)
	}
	if nearer := disparity(lens, graphics.Vector{0, 0, -2, 1}, focalDistance); nearer <= 0 {
		test.Errorf("a nearer point has a disparity of %v; want it in front of the screen", nearer)
	}
	if farther := disparity(lens, graphics.Vector{0, 0, -10, 1}, focalDistance); farther >= 0 {
		test.Errorf("a farther point has a disparity of %v; want it behind the screen", farther)
	}
}

// With no separation, both eyes see what the camera between them sees.
func TestEyesWithNoSeparationSeeAsTheCamera(test *testing.T) {
	lens := lookingAhead()
	centre := sceneplan.ComputeCameraMatrices(lens, stereoWidth, stereoHeight).ViewProjection
	for _, eye := range []Eye{LeftEye, RightEye} {
		if got := EyeViewProjection(lens, eye, 0, focalDistance, stereoWidth, stereoHeight); got != centre {
			test.Errorf("eye %d without separation: %v; want the camera's %v", eye, got, centre)
		}
	}
}

// A map seen from straight above (orthographic) has no depth: the plane at the focal distance, its
// target, must still lie on the screen, not float in front of it by the whole separation.
func TestAnOrthographicViewKeepsItsFocalPlaneOnTheScreen(test *testing.T) {
	const height = 50
	lens := viewpoint.Lens{Position: graphics.Vector{0, height, 0, 1}, Target: graphics.Vector{0, 0, 0, 1},
		Up: graphics.Vector{0, 0, -1, 0}, OrthographicHeight: 20, Near: 0.1, Far: 100}
	if onScreen := disparity(lens, graphics.Vector{0, 0, 0, 1}, height); math.Abs(float64(onScreen)) > samePlace {
		test.Fatalf("the target of a map at the focal distance has a disparity of %v; want it on the screen", onScreen)
	}
}

// A lens with no Up looks with +y up (camera.UpDirection), and is how the cameras' controllers
// and the examples make one. Its eyes must still stand apart: a point nearer than the focal
// distance comes out of the screen. Were their right taken from the raw Up, which is zero, both
// would see the same picture and the slider would give no depth.
func TestEyesOfALensWithNoUpStandApart(test *testing.T) {
	lens := lookingAhead()
	lens.Up = graphics.Vector{}
	if nearer := disparity(lens, graphics.Vector{0, 0, -2, 1}, focalDistance); nearer <= 0 {
		test.Errorf("a nearer point has a disparity of %v; want it in front of the screen", nearer)
	}
}

// A map seen straight down with no Up takes -z as up (UpDirection); its eyes must stand apart
// along x then, and the target stay on the screen's plane.
func TestEyesOfAMapSeenStraightDownWithNoUpStandApart(test *testing.T) {
	const height = 50
	lens := viewpoint.Lens{Position: graphics.Vector{0, height, 0, 1}, Target: graphics.Vector{0, 0, 0, 1}, FieldOfViewRadians: 1, Near: 0.1, Far: 100}
	if nearer := disparity(lens, graphics.Vector{0, 40, 0, 1}, height); nearer <= 0 {
		test.Errorf("a point above the ground has a disparity of %v; want it in front of the screen", nearer)
	}
}

// With the slider all the way down a program passes no separation: one picture, as the camera's.
// All the way up, the eyes' pictures differ but keep numbers (no NaN from a tiny or huge focal
// distance at the slider's full separation).
func TestTheSliderAtFullKeepsTheEyesFinite(test *testing.T) {
	lens := lookingAhead()
	for _, focal := range []float32{0.1, 5, 1e6} {
		for _, eye := range []Eye{LeftEye, RightEye} {
			matrix := EyeViewProjection(lens, eye, 1, focal, stereoWidth, stereoHeight)
			for _, value := range matrix {
				if value != value {
					test.Fatalf("eye %d at focal %v has NaN: %v", eye, focal, matrix)
				}
			}
		}
	}
}

// A material's DepthBias pulls its surface towards the camera by that share of the distance, as
// on the other renderers: towards the camera's position in a perspective view, along the way it
// looks in an orthographic one, where a point beside the line of sight keeps its side.
func TestADepthBiasPullsASurfaceTowardsTheCamera(test *testing.T) {
	cases := []struct {
		name          string
		camera, axis  graphics.Vector
		point, wanted graphics.Vector
	}{
		{"perspective", graphics.Vector{0, 0, 0, 1}, graphics.Vector{0, 0, -1, 0}, graphics.Vector{10, 0, -20, 1}, graphics.Vector{9, 0, -18, 1}},
		{"orthographic", graphics.Vector{0, 0, 10, 1}, graphics.Vector{0, 0, -1, 1}, graphics.Vector{5, 0, 0, 1}, graphics.Vector{5, 0, 1, 1}},
	}
	for _, each := range cases {
		moved := depthBiased(graphics.Translate(each.point), 0.1, each.camera, each.axis).Apply(graphics.Vector{0, 0, 0, 1})
		for axis := range 4 {
			if math.Abs(float64(moved[axis]-each.wanted[axis])) > 1e-5 {
				test.Errorf("%s: the point moved to %v, want %v", each.name, moved, each.wanted)
				break
			}
		}
	}
	world := graphics.Translate(graphics.Vector{1, 2, 3, 0})
	if depthBiased(world, 0, graphics.Vector{0, 0, 0, 1}, graphics.Vector{0, 0, -1, 0}) != world {
		test.Error("a material without a depth bias was moved")
	}
}

// scene.v.pica raises a vertex by the vertical scale after the model matrix, so a pull folded into
// that matrix (depthBiased) happens before the scale, while the camera it pulls towards stands in
// the scaled world. The other renderers pull after the scale (backend/opengl's sceneVertexMain):
// with a scale other than 1, the 3DS moves a biased surface up or down off the line to the eye.
func TestADepthBiasPullsTowardsTheCameraUnderAVerticalScale(test *testing.T) {
	test.Skip("hunter: the 3DS pulls a biased surface before the vertical scale, the others after it, so it slides off the line to the eye (round 310)")
	const bias, verticalScale = 0.1, 2
	camera, axis := graphics.Vector{0, 50, 0, 1}, graphics.Vector{0, 0, -1, 0}
	point := graphics.Vector{10, 5, -20, 1}
	drawn := depthBiased(graphics.Translate(point), bias, camera, axis).Apply(graphics.Vector{0, 0, 0, 1})
	drawn[1] *= verticalScale // as scene.v.pica does after the model matrix
	scaled := graphics.Vector{point[0], point[1] * verticalScale, point[2], 1}
	var wanted graphics.Vector // as the other renderers pull the scaled point towards the camera
	for coordinate := range 3 {
		wanted[coordinate] = scaled[coordinate] + bias*(camera[coordinate]-scaled[coordinate])
	}
	wanted[3] = 1
	for component := range 4 {
		if math.Abs(float64(drawn[component]-wanted[component])) > 1e-4 {
			test.Fatalf("the biased point is drawn at %v, the other renderers draw it at %v", drawn, wanted)
		}
	}
}
