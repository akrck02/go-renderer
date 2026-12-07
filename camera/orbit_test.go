package camera

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/viewpoint"
)

func TestSpreadingTwoFingersComesCloserAndTurningThemTurnsTheOrbit(test *testing.T) {
	orbit := NewOrbit(graphics.Vector{0, 0, 0, 1}, 100)
	before := orbit.Distance
	orbit.Gesture(input.Gesture{Spread: 2, CenterX: 400, CenterY: 400}, 800, 800)
	if orbit.Distance != before/2 {
		test.Fatalf("distance = %v, want half of %v", orbit.Distance, before)
	}
	orbit.Gesture(input.Gesture{Spread: 1, Turn: 0.5, CenterX: 400, CenterY: 400}, 800, 800)
	if math.Abs(orbit.Yaw-(-0.1)) > 1e-9 {
		test.Fatalf("yaw = %v, want 0.4 - 0.5", orbit.Yaw)
	}
}

func TestPinchingInTheMiddleKeepsTheTarget(test *testing.T) {
	orbit := NewOrbit(graphics.Vector{0, 0, 0, 1}, 100)
	orbit.Gesture(input.Gesture{Spread: 2, CenterX: 400, CenterY: 300}, 800, 600)
	if orbit.Target[0] != 0 || orbit.Target[2] != 0 {
		test.Fatalf("target moved to %v pinching at the window's middle", orbit.Target)
	}
}

// What is under the fingers stays under them: pinching on the right comes closer to the right.
func TestPinchingComesCloserToWhatIsBetweenTheFingers(test *testing.T) {
	orbit := NewOrbit(graphics.Vector{0, 0, 0, 1}, 100)
	orbit.Yaw = 0 // the screen's right is +X
	const width, height, fingersRight = 800, 600, 200.0
	worldPerPixel := func() float64 { return orbit.Distance / height * 0.9 }
	underFingersBefore := fingersRight * worldPerPixel()
	orbit.Gesture(input.Gesture{Spread: 2, CenterX: width/2 + fingersRight, CenterY: height / 2}, width, height)
	underFingersAfter := float64(orbit.Target[0]) + fingersRight*worldPerPixel()
	if math.Abs(underFingersAfter-underFingersBefore) > 1e-3 {
		test.Fatalf("under the fingers: x %v before, %v after; want the same point", underFingersBefore, underFingersAfter)
	}
}

// Fingers turning a quarter counterclockwise around the window's middle: what was on its right
// is now above it, as when turning a paper map.
func TestTurningTwoFingersTurnsTheGroundWithThem(test *testing.T) {
	orbit := NewOrbit(graphics.Vector{0, 0, 0, 1}, 100)
	rightX, rightZ := orbit.groundOffset(100, 0, 600)
	orbit.Gesture(input.Gesture{Spread: 1, Turn: math.Pi / 2, CenterX: 400, CenterY: 300}, 800, 600)
	aboveX, aboveZ := orbit.groundOffset(0, -100, 600)
	if math.Abs(aboveX-rightX) > 1e-3 || math.Abs(aboveZ-rightZ) > 1e-3 {
		test.Fatalf("above the middle is %v, %v; want what was on its right, %v, %v", aboveX, aboveZ, rightX, rightZ)
	}
}

// Pinching, turning and moving all at once, away from the middle: the ground under the fingers
// stays under them.
func TestTheGroundStaysBetweenTheFingers(test *testing.T) {
	orbit := NewOrbit(graphics.Vector{0, 0, 0, 1}, 100)
	const width, height = 800, 600
	gesture := input.Gesture{Spread: 1.3, Turn: 0.4, PanX: 30, PanY: -20, CenterX: 600, CenterY: 150}
	underX, underZ := orbit.groundOffset(gesture.CenterX-gesture.PanX-width/2, gesture.CenterY-gesture.PanY-height/2, height)
	groundX, groundZ := float64(orbit.Target[0])+underX, float64(orbit.Target[2])+underZ
	orbit.Gesture(gesture, width, height)
	underX, underZ = orbit.groundOffset(gesture.CenterX-width/2, gesture.CenterY-height/2, height)
	nowX, nowZ := float64(orbit.Target[0])+underX, float64(orbit.Target[2])+underZ
	if math.Abs(nowX-groundX) > 1e-3 || math.Abs(nowZ-groundZ) > 1e-3 {
		test.Fatalf("under the fingers: %v, %v before, %v, %v after", groundX, groundZ, nowX, nowZ)
	}
}

// Two fingers on a window of no height, read at NaN, or whose middle jumps to 1e300 for a frame
// (all numbers, so no guard against NaN sees it), leave the orbit somewhere.
func TestATwoFingerGestureOnAnOddWindowDoesNotLoseTheOrbit(test *testing.T) {
	gestures := map[string]struct {
		gesture       input.Gesture
		width, height int
	}{
		"a window of height 0": {input.Gesture{Spread: 1.5, Turn: 0.2, PanX: 30, PanY: 10, CenterX: 100, CenterY: 50}, 800, 0},
		"fingers at NaN":       {input.Gesture{Spread: math.NaN(), Turn: 0.2, CenterX: math.NaN(), CenterY: 50}, 800, 600},
		"a spread of infinity": {input.Gesture{Spread: math.Inf(1), CenterX: 400, CenterY: 300}, 800, 600},
		"fingers at 1e300":     {input.Gesture{Spread: 1, PanX: 1e300, CenterX: 1e300, CenterY: 300}, 800, 600},
	}
	for name, each := range gestures {
		orbit := NewOrbit(graphics.Vector{0, 0, 0, 1}, 100)
		orbit.Gesture(each.gesture, each.width, each.height)
		var lens viewpoint.Lens
		orbit.Update(nil, 1.0/60, &lens)
		if !isFinitePoint(lens.Position) || !isFinitePoint(lens.Target) {
			test.Errorf("after %s the orbit is at %v looking at %v", name, lens.Position, lens.Target)
		}
	}
}

func TestTheOrbitsKeysTurnTiltAndZoom(test *testing.T) {
	start := NewOrbit(graphics.Vector{0, 0, 0, 1}, 100)
	cases := []struct {
		keys []input.Key
		want func(orbit *Orbit) bool
	}{
		{[]input.Key{input.KeyLeft}, func(orbit *Orbit) bool { return orbit.Yaw > start.Yaw }},
		{[]input.Key{input.KeyRight}, func(orbit *Orbit) bool { return orbit.Yaw < start.Yaw }},
		{[]input.Key{input.KeyUp}, func(orbit *Orbit) bool { return orbit.Pitch > start.Pitch }},
		{[]input.Key{input.KeyDown}, func(orbit *Orbit) bool { return orbit.Pitch < start.Pitch }},
		{[]input.Key{input.KeyPlus}, func(orbit *Orbit) bool { return orbit.Distance < start.Distance }},
		{[]input.Key{input.KeyMinus}, func(orbit *Orbit) bool { return orbit.Distance > start.Distance }},
		{[]input.Key{input.KeyLeft, input.KeyRight, input.KeyUp, input.KeyDown, input.KeyPlus, input.KeyMinus},
			func(orbit *Orbit) bool {
				return same(orbit.Yaw, start.Yaw) && same(orbit.Pitch, start.Pitch) && same(orbit.Distance, start.Distance)
			}},
	}
	for _, each := range cases {
		orbit := NewOrbit(graphics.Vector{0, 0, 0, 1}, 100)
		afterHolding(orbit, each.keys...)
		if !each.want(orbit) {
			test.Errorf("after %v: yaw %v, pitch %v, distance %v", each.keys, orbit.Yaw, orbit.Pitch, orbit.Distance)
		}
	}
}

func TestTheOrbitKeepsItsTiltAndDistanceWithinTheirLimits(test *testing.T) {
	orbit := NewOrbit(graphics.Vector{0, 0, 0, 1}, 100)
	var lens viewpoint.Lens
	for _, wild := range []struct{ pitch, distance float64 }{{-3, 1e-9}, {3, 1e9}} {
		orbit.Pitch, orbit.Distance = wild.pitch, wild.distance
		orbit.Update(nil, 0, &lens)
		if orbit.Pitch < 0.02 || orbit.Pitch > 1.55 || orbit.Distance < orbit.MinimumDistance || orbit.Distance > orbit.MaximumDistance {
			test.Fatalf("pitch %v and distance %v after asking for %+v", orbit.Pitch, orbit.Distance, wild)
		}
	}
}

func TestTheOrbitsCameraStaysAboveTheExaggeratedGround(test *testing.T) {
	orbit := NewOrbit(graphics.Vector{0, 0, 0, 1}, 100)
	orbit.Ground, orbit.VerticalScale, orbit.GroundClearance = flatGround(10), 3, 1
	orbit.Pitch = 0.02 // nearly level: the camera would be at the target's height
	var lens viewpoint.Lens
	orbit.Update(nil, 0, &lens)
	if lens.Position[1] < 31-0.001 {
		test.Fatalf("the camera is at y = %v, under the ground drawn at 30 plus its clearance", lens.Position[1])
	}
}

// groundDistance is how far apart two points are on the ground, from above.
func groundDistance(from, to graphics.Vector) float64 {
	return math.Hypot(float64(to[0]-from[0]), float64(to[2]-from[2]))
}

func TestTheStickUpMovesTheOrbitAwayFromTheCamera(test *testing.T) {
	orbit := NewOrbit(graphics.Vector{0, 0, 0, 1}, 100)
	var camera viewpoint.Lens
	state := input.NewState()
	state.WindowWidth, state.WindowHeight = 400, 240
	orbit.Update(state, 0.1, &camera)
	eye, before := camera.Position, orbit.Target
	state.Feed().SetStick(0, 1)
	orbit.Update(state, 0.5, &camera)
	if groundDistance(eye, orbit.Target) <= groundDistance(eye, before) {
		test.Fatalf("the target went from %v to %v: not away from the camera at %v", before, orbit.Target, eye)
	}
}

func TestScrollingUpBringsTheOrbitCloser(test *testing.T) {
	orbit := NewOrbit(graphics.Vector{0, 0, 0, 1}, 100)
	before := orbit.Distance
	state := input.NewState()
	state.Feed().AddScroll(1)
	var lens viewpoint.Lens
	orbit.Update(state, 0, &lens)
	if orbit.Distance >= before {
		test.Fatalf("scrolling up took the orbit from %v to %v", before, orbit.Distance)
	}
}

// A right drag, or a left drag with Shift held, pans: the target moves over the ground and the
// orbit keeps its heading. A left drag alone turns it instead.
func TestARightDragOrAShiftedLeftDragPansAndALeftDragTurns(test *testing.T) {
	for _, each := range []struct {
		name        string
		button      input.MouseButton
		shift, pans bool
	}{
		{"a right drag", input.MouseRight, false, true},
		{"a left drag with Shift", input.MouseLeft, true, true},
		{"a left drag", input.MouseLeft, false, false},
	} {
		orbit := NewOrbit(graphics.Vector{0, 0, 0, 1}, 100)
		yaw, target := orbit.Yaw, orbit.Target
		state := input.NewState()
		state.WindowWidth, state.WindowHeight = 400, 240
		state.Feed().SetKey(input.KeyShift, each.shift)
		state.Feed().SetButton(each.button, true)
		state.Feed().MoveCursor(200, 120)
		state.Feed().MoveCursor(260, 120)
		var lens viewpoint.Lens
		orbit.Update(state, 0, &lens)
		panned, turned := orbit.Target != target, orbit.Yaw != yaw
		if panned != each.pans || turned == each.pans {
			test.Errorf("%s: panned %v, turned %v; want panned %v", each.name, panned, turned, each.pans)
		}
	}
}
