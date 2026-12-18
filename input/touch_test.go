package input

import (
	"math"
	"testing"
	"time"
)

func TestATapIsAClickWhereTheFingerWas(test *testing.T) {
	state := NewState()
	var pointer TouchPointer
	pointer.Begin(state, 1, 300, 600, 3)
	if !state.ButtonPressed(MouseLeft) || state.CursorX != 100 || state.CursorY != 200 {
		test.Fatalf("pressed %v at %v, %v; want a press at 100, 200 layout pixels", state.ButtonPressed(MouseLeft), state.CursorX, state.CursorY)
	}
	pointer.End(state, 1, 303, 600, 3)
	if !state.ButtonReleased(MouseLeft) || state.CursorX != 101 {
		test.Fatalf("released %v at %v; want a release at 101", state.ButtonReleased(MouseLeft), state.CursorX)
	}
}

func TestASecondFingerLetsThePointerGo(test *testing.T) {
	state := NewState()
	var pointer TouchPointer
	pointer.Begin(state, 1, 100, 100, 1)
	pointer.Begin(state, 2, 500, 500, 1)
	if state.Button(MouseLeft) {
		test.Fatal("two fingers are a gesture: the pointer should not stay pressed")
	}
	if len(state.Touches()) != 2 {
		test.Fatalf("touches = %v, want both fingers", state.Touches())
	}
	pointer.End(state, 2, 500, 500, 1)
	pointer.Move(state, 1, 140, 100, 1)
	if state.Button(MouseLeft) || state.CursorX != 100 {
		test.Fatal("the first finger left alone should not drag: the pointer comes back with the next finger")
	}
	pointer.End(state, 1, 140, 100, 1)
	pointer.Begin(state, 3, 50, 60, 1)
	if !state.Button(MouseLeft) || state.CursorX != 50 {
		test.Fatal("a new finger after all were lifted should press again")
	}
}

func TestACancelledGestureReleasesEverything(test *testing.T) {
	state := NewState()
	var pointer TouchPointer
	pointer.Begin(state, 1, 100, 100, 1)
	pointer.Cancel(state)
	if state.Button(MouseLeft) || len(state.Touches()) != 0 {
		test.Fatal("the button or a finger stays after the system took the gesture")
	}
}

func TestTwoFingersPinchTwistAndPan(test *testing.T) {
	state := NewState()
	var follower TwoFingers
	state.Feed().SetTouch(1, 100, 100)
	state.Feed().SetTouch(2, 200, 100)
	if _, ok := follower.Step(state); ok {
		test.Fatal("a gesture starts at the step after the fingers came down")
	}
	// apart to twice the distance, turned a quarter counterclockwise, the middle moved right by 10
	state.Feed().SetTouch(1, 160, 200)
	state.Feed().SetTouch(2, 160, 0)
	gesture, ok := follower.Step(state)
	if !ok {
		test.Fatal("no gesture with two fingers")
	}
	if math.Abs(gesture.Spread-2) > 1e-9 || math.Abs(gesture.Turn-math.Pi/2) > 1e-9 || gesture.PanX != 10 || gesture.PanY != 0 {
		test.Fatalf("gesture = %+v, want spread 2, a quarter turn, pan 10, 0", gesture)
	}
	state.Feed().LiftTouch(2)
	if _, ok := follower.Step(state); ok {
		test.Fatal("one finger is no gesture")
	}
}

func TestTheUnclaimedCopyKeepsItsOwnTouches(test *testing.T) {
	state := NewState()
	state.Feed().SetTouch(1, 10, 10)
	copied := state.Unclaimed()
	copied.Feed().SetTouch(1, 99, 99)
	if state.Touches()[0].X != 10 {
		test.Fatal("changing the copy's touches changed the state's")
	}
}

func TestALiftedFingerLeavesNothingUnderIt(test *testing.T) {
	state := NewState()
	var pointer TouchPointer
	pointer.Begin(state, 1, 100, 200, 1)
	state.Feed().EndFrame()
	pointer.End(state, 1, 100, 200, 1)
	if state.CursorX != 100 || !state.ButtonReleased(MouseLeft) {
		test.Fatal("the release does not land where the finger was")
	}
	state.Feed().EndFrame()
	if state.CursorX > -1000 {
		test.Fatalf("cursor still at %v after the frame: a control there would stay lit", state.CursorX)
	}
	pointer.Begin(state, 2, 50, 60, 1)
	if state.CursorX != 50 || state.CursorDeltaX != 0 {
		test.Fatalf("next touch at %v with a movement of %v: want it there, with no jump", state.CursorX, state.CursorDeltaX)
	}
	state.Feed().EndFrame()
	if state.CursorX != 50 {
		test.Fatal("a finger down was taken off the window")
	}
}

func TestTheBackIsAnsweredOnceOrLeftUnanswered(test *testing.T) {
	state := NewState()
	state.Feed().PressBack()
	if !state.TakeBack() || state.TakeBack() {
		test.Fatal("a back is taken once, by the first part of the program that asks")
	}
	state.Feed().EndFrame()
	if state.Feed().BackUnanswered() {
		test.Fatal("a taken back was left unanswered")
	}
	state.Feed().PressBack()
	state.Feed().EndFrame()
	if !state.Feed().BackUnanswered() || state.Feed().BackUnanswered() {
		test.Fatal("a back nobody took is told once")
	}
	if state.TakeBack() {
		test.Fatal("a back is answered in its own step only")
	}
}

// A pinch over a panel is the panel's: when the interface claims the mouse, the copy the viewer
// gives its cameras has no fingers, so the camera does not zoom under the panel too.
func TestFingersOverAClaimingInterfaceAreNotTheCamerasToo(test *testing.T) {
	state := NewState()
	state.Feed().SetTouch(1, 10, 10)
	state.Feed().SetTouch(2, 50, 10)
	if free := state.Unclaimed(); len(free.Touches()) != 2 {
		test.Fatalf("with nothing claimed the copy has %d fingers, want 2", len(free.Touches()))
	}
	state.ClaimMouse()
	if free := state.Unclaimed(); len(free.Touches()) != 0 {
		test.Errorf("over an interface that claimed the mouse the copy has %d fingers, want none", len(free.Touches()))
	}
	if len(state.Touches()) != 2 {
		test.Error("the interface lost its own fingers")
	}
}

// Giving the cameras their copy at every step of a gesture allocates nothing.
func TestTheUnclaimedCopyOfFingersAllocatesNothing(test *testing.T) {
	state := NewState()
	state.Feed().SetTouch(1, 10, 10)
	state.Feed().SetTouch(2, 50, 10)
	state.Unclaimed()
	if allocations := testing.AllocsPerRun(20, func() { _ = state.Unclaimed() }); allocations != 0 {
		test.Errorf("a copy with two fingers allocated %v times", allocations)
	}
}

func TestLiftingAFingerThatIsNotDownChangesNothing(test *testing.T) {
	state := NewState()
	state.Feed().SetTouch(1, 10, 20)
	state.Feed().LiftTouch(7)
	touches := state.Touches()
	if len(touches) != 1 || touches[0] != (Touch{Finger: 1, X: 10, Y: 20}) {
		test.Fatalf("touches %+v, want only finger 1 at (10, 20)", touches)
	}
}

// A finger is no click once it rolls past 4 layout pixels, but a phone itself counts a touch as a
// tap until it moves past its touch slop (Android's ViewConfiguration: 8 dp, the layout pixels the
// TouchPointer is given), so taps a phone would take are lost.
func TestATapThatRollsLessThanAPhonesTouchSlopIsAClick(test *testing.T) {
	const androidTouchSlop = 8.0
	state := NewState()
	var pointer TouchPointer
	pointer.Begin(state, 1, 100, 100, 1)
	state.Feed().EndFrame()
	pointer.End(state, 1, 100+androidTouchSlop*0.75, 100, 1)
	if !state.Clicked(MouseLeft) {
		test.Error("a tap that rolled 6 layout pixels is no click")
	}
}

// How far a press may wander and still click depends on what pressed, not on the screen: a finger
// wobbles more than a mouse (Android allows it 8 dp, iOS 10 points; Windows a mouse 4 pixels), and
// a TouchPointer already turns screen pixels into layout pixels, the same size on any screen.
func TestAFingerMayWanderFartherThanAMouseOnAnyScreen(test *testing.T) {
	for _, example := range []struct {
		name          string
		scale         float32 // screen pixels per layout pixel
		wanderScreen  float32 // how far the finger moves, in screen pixels
		fingerClicked bool
	}{
		{"6 layout pixels on a plain screen", 1, 6, true},
		{"6 layout pixels on a dense phone", 3, 18, true},
		{"10 layout pixels on a dense phone", 3, 30, false},
	} {
		state := NewState()
		var pointer TouchPointer
		pointer.Begin(state, 1, 300, 300, example.scale)
		state.Feed().EndFrame()
		pointer.Move(state, 1, 300+example.wanderScreen, 300, example.scale)
		state.Feed().EndFrame()
		pointer.End(state, 1, 300+example.wanderScreen, 300, example.scale)
		if state.Clicked(MouseLeft) != example.fingerClicked {
			test.Errorf("a finger, %s: clicked %v, want %v", example.name, state.Clicked(MouseLeft), example.fingerClicked)
		}
	}
	state := NewState()
	feed := state.Feed()
	feed.MoveCursor(100, 100)
	feed.SetButton(MouseLeft, true)
	feed.MoveCursor(106, 100)
	feed.SetButton(MouseLeft, false)
	if state.Clicked(MouseLeft) {
		test.Error("a mouse that wandered 6 pixels clicked; a finger may, a mouse may not")
	}
}

// Two quick taps are a double tap even when the second lands a little off the first: a finger
// cannot hit the same pixel twice (Chromium allows 20 DIP between them, Android 100 dp). A mouse
// keeps its tighter 4 pixels.
func TestTwoQuickTapsAFewPixelsApartAreADoubleTap(test *testing.T) {
	now := time.Unix(0, 0)
	state := NewState()
	state.Now = func() time.Time { return now }
	var pointer TouchPointer
	pointer.Begin(state, 1, 300, 300, 3)
	pointer.End(state, 1, 300, 300, 3)
	state.Feed().EndFrame()
	now = now.Add(150 * time.Millisecond)
	pointer.Begin(state, 2, 330, 315, 3) // 10 and 5 layout pixels off
	if clicks := state.Clicks(MouseLeft); clicks != 2 {
		test.Errorf("a second tap 10 layout pixels off, 0.15 s later, is click %d, want 2", clicks)
	}
	state.Feed().EndFrame()
	feed := state.Feed()
	feed.SetButton(MouseLeft, false)
	feed.MoveCursor(500, 500)
	feed.SetButton(MouseLeft, true)
	feed.SetButton(MouseLeft, false)
	feed.EndFrame()
	now = now.Add(150 * time.Millisecond)
	feed.MoveCursor(510, 505)
	feed.SetButton(MouseLeft, true)
	if clicks := state.Clicks(MouseLeft); clicks != 1 {
		test.Errorf("a mouse's second press 10 pixels off is click %d, want 1", clicks)
	}
}

// Two taps that arrive within one step (a slow frame on a phone, two fingers in quick turn) are
// each read where they were: the second finger's move waits after the first tap's release, and
// its press makes it at once, so the second tap is pressed, counted and read at its own place.
// Two taps far apart are two single taps, the second read where it was, not a double tap
// measured from where the first one was.
func TestTwoTapsFarApartInOneStepAreEachReadWhereTheyWere(test *testing.T) {
	state := NewState()
	var pointer TouchPointer
	pointer.Begin(state, 1, 100, 100, 1)
	pointer.End(state, 1, 100, 100, 1)
	pointer.Begin(state, 2, 400, 300, 1)
	if clicks := state.Clicks(MouseLeft); clicks != 1 {
		test.Fatalf("the second tap, far from the first, counts as click %d, want 1", clicks)
	}
	pointer.End(state, 2, 400, 300, 1)
	if !state.Clicked(MouseLeft) || state.CursorX != 400 || state.CursorY != 300 {
		test.Fatalf("the step reads a click %v at (%v, %v), want one at the second tap's (400, 300)",
			state.Clicked(MouseLeft), state.CursorX, state.CursorY)
	}
}

// Two taps on the same place within one step are a double tap, as they are across two steps.
func TestTwoTapsOnOnePlaceInOneStepAreADoubleTap(test *testing.T) {
	state := NewState()
	var pointer TouchPointer
	pointer.Begin(state, 1, 100, 100, 1)
	pointer.End(state, 1, 100, 100, 1)
	pointer.Begin(state, 2, 102, 101, 1)
	if clicks := state.Clicks(MouseLeft); clicks != 2 {
		test.Fatalf("a second tap on the same place counts as click %d, want 2", clicks)
	}
}

// Two fingers lifted and put down again between two steps are a new gesture, not a pinch and a
// pan from where the first two were: Android and the browsers give a new finger the lowest
// number free, so the new pair has the old pair's numbers, and a quick second pinch elsewhere
// jumps the camera across the scene.
func TestTwoFingersPutDownAgainBetweenStepsStartANewGesture(test *testing.T) {
	state := NewState()
	var pointer TouchPointer
	var follower TwoFingers
	pointer.Begin(state, 0, 0, 0, 1)
	pointer.Begin(state, 1, 100, 0, 1)
	follower.Step(state)
	state.Feed().EndFrame()
	pointer.End(state, 0, 0, 0, 1)
	pointer.End(state, 1, 100, 0, 1)
	pointer.Begin(state, 0, 500, 500, 1)
	pointer.Begin(state, 1, 510, 500, 1)
	if gesture, following := follower.Step(state); following {
		test.Errorf("two fingers just put down read as %+v", gesture)
	}
}

// pinchStep puts two fingers down at a spread, optionally claims the mouse, and follows the
// gesture on the cameras' copy, as the viewer does every step.
func pinchStep(state *State, follower *TwoFingers, spread float64, claimed bool) (Gesture, bool) {
	state.Feed().SetTouch(1, 100, 100)
	state.Feed().SetTouch(2, 100+spread, 100)
	if claimed {
		state.ClaimMouse()
	}
	copied := state.Unclaimed()
	gesture, following := follower.Step(&copied)
	state.Feed().EndFrame()
	return gesture, following
}

// A pinch that passes over a panel for a step, which claims the mouse, starts again when the
// panel lets go: the camera does not jump by all the spread it did not see.
func TestAPinchClaimedForAStepStartsAgainAfterIt(test *testing.T) {
	state, follower := NewState(), &TwoFingers{}
	pinchStep(state, follower, 100, false)
	if _, following := pinchStep(state, follower, 120, true); following {
		test.Error("the camera followed a pinch the panel claimed")
	}
	if gesture, following := pinchStep(state, follower, 400, false); following {
		test.Errorf("the step after the claim spread the camera by %v: the pinch did not start again", gesture.Spread)
	}
	if gesture, following := pinchStep(state, follower, 440, false); !following || gesture.Spread != 1.1 {
		test.Errorf("the step after that gave %+v, %v: want a spread of 1.1", gesture, following)
	}
}

// The copy's fingers are its own: lifting one from the copy leaves the state's, and the next
// copy, with every finger.
func TestLiftingAFingerFromTheCopyLeavesTheState(test *testing.T) {
	state := NewState()
	state.Feed().SetTouch(1, 10, 10)
	state.Feed().SetTouch(2, 50, 10)
	copied := state.Unclaimed()
	copied.Feed().LiftTouch(1)
	if len(state.Touches()) != 2 || state.Touches()[0].Finger != 1 {
		test.Errorf("lifting a finger from the copy changed the state's fingers to %v", state.Touches())
	}
	if next := state.Unclaimed(); len(next.Touches()) != 2 {
		test.Errorf("the next copy has %d fingers, want 2", len(next.Touches()))
	}
}

// Fingers move on every event of a gesture, and the pointer and the two-finger follower read
// them every step: once the list of touches has grown, none of it allocates.
func TestFingersAndTheirGesturesAllocateNothing(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	var pointer TouchPointer
	var fingers TwoFingers
	allocations := allocationsAfterWarmUp(state, func() {
		pointer.Begin(state, 1, 10, 10, 1)
		pointer.Move(state, 1, 12, 12, 1)
		pointer.End(state, 1, 12, 12, 1)
		feed.SetTouch(1, 10, 10)
		feed.SetTouch(2, 20, 20)
		_, _ = fingers.Step(state)
		feed.SetTouch(2, 30, 30)
		_, _ = fingers.Step(state)
		_ = state.Touches()
		feed.LiftTouch(2)
		feed.ClearTouches()
	})
	if allocations != 0 {
		test.Errorf("fingers and their gestures allocated %v times a step", allocations)
	}
}
