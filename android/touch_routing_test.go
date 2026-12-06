package android

import (
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// Pointers of a touch screen that takes a pen, as Android reports them: a finger and a pen, each
// with the id it keeps while down, in screen pixels.
var (
	restingHand = touchPoint{finger: 0, x: 400, y: 600}
	penTip      = touchPoint{finger: 1, x: 200, y: 100, pen: true}
)

// routerStep is one motion event sent through a touch router, and what a program must see after it.
type routerStep struct {
	name          string
	event         motionEvent
	wantLeft      bool // the left button held
	wantTouches   int
	wantCameDown  bool
	wantExploring bool
}

// runRouter sends each step's event through one router and checks what follows it.
func runRouter(test *testing.T, steps []routerStep) {
	test.Helper()
	state, router := input.NewState(), touchRouter{}
	for _, step := range steps {
		cameDown, explored := router.follow(state, step.event, screenScale)
		if held := state.Button(input.MouseLeft); held != step.wantLeft {
			test.Errorf("%s: the left button is held %v, want %v", step.name, held, step.wantLeft)
		}
		if touches := len(state.Touches()); touches != step.wantTouches {
			test.Errorf("%s: %d touches, want %d", step.name, touches, step.wantTouches)
		}
		if cameDown != step.wantCameDown || explored != step.wantExploring {
			test.Errorf("%s: came down %v and explored %v, want %v and %v",
				step.name, cameDown, explored, step.wantCameDown, step.wantExploring)
		}
	}
}

// Android marks every event of a touch screen that can take a stylus as a stylus's, fingers
// included, and asks programs to tell a stylus by each pointer's tool. Fingers are touches: two
// make a pinch, which a pen-only route would lose.
func TestAFingerOnAScreenThatTakesAPenIsStillAFinger(test *testing.T) {
	second := touchPoint{finger: 2, x: 500, y: 700}
	runRouter(test, []routerStep{
		{name: "a finger comes down", event: motionEvent{action: actionDown, pointers: []touchPoint{restingHand}},
			wantLeft: true, wantTouches: 1, wantCameDown: true},
		{name: "a second finger comes down", event: motionEvent{action: actionPointerDown, actionPointer: 1,
			pointers: []touchPoint{restingHand, second}}, wantLeft: false, wantTouches: 2, wantCameDown: true},
	})
}

// A pen that touches first holds the left button; a hand resting beside it is left out. When the
// pen lifts first, Android tells it with POINTER_UP, not UP: the button must go then, or it stays
// held, a drag with nothing touching, until the pen comes back. When the pen touches again with the
// palm still down, Android tells it with POINTER_DOWN: the press begins at once, or a quick tap
// that does not move clicks nothing.
func TestAPenBesideARestingHandPressesAndLetsGoAsItTouchesAndLifts(test *testing.T) {
	runRouter(test, []routerStep{
		{name: "the pen touches", event: motionEvent{action: actionDown, pointers: []touchPoint{penTip}},
			wantLeft: true, wantCameDown: true},
		{name: "a palm comes down beside it", event: motionEvent{action: actionPointerDown, actionPointer: 1,
			pointers: []touchPoint{penTip, restingHand}}, wantLeft: true},
		{name: "the pen lifts, the palm stays", event: motionEvent{action: actionPointerUp, actionPointer: 0,
			pointers: []touchPoint{penTip, restingHand}}, wantLeft: false},
		{name: "the palm moves alone", event: motionEvent{action: actionMove, pointers: []touchPoint{restingHand}},
			wantLeft: false},
		{name: "the pen touches again", event: motionEvent{action: actionPointerDown, actionPointer: 1,
			pointers: []touchPoint{restingHand, penTip}}, wantLeft: true, wantCameDown: true},
		{name: "the pen lifts again", event: motionEvent{action: actionPointerUp, actionPointer: 1,
			pointers: []touchPoint{restingHand, penTip}}, wantLeft: false},
		{name: "the palm lifts", event: motionEvent{action: actionUp, pointers: []touchPoint{restingHand}},
			wantLeft: false},
	})
}

// A touch keeps the route it began with until every pointer lifts: a pen that comes down beside a
// finger already touching is one more finger, so switching halfway leaves no button held or touch
// down for good.
func TestAPenThatJoinsAFingersTouchIsOneMoreFinger(test *testing.T) {
	runRouter(test, []routerStep{
		{name: "a finger comes down", event: motionEvent{action: actionDown, pointers: []touchPoint{restingHand}},
			wantLeft: true, wantTouches: 1, wantCameDown: true},
		{name: "the pen comes down beside it", event: motionEvent{action: actionPointerDown, actionPointer: 1,
			pointers: []touchPoint{restingHand, penTip}}, wantTouches: 2, wantCameDown: true},
		{name: "the finger lifts, the pen stays", event: motionEvent{action: actionPointerUp, actionPointer: 0,
			pointers: []touchPoint{restingHand, penTip}}, wantTouches: 1},
		{name: "the pen lifts", event: motionEvent{action: actionUp, pointers: []touchPoint{penTip}}},
	})
}

// A hover belongs to no touch: a pen above the screen moves the cursor, and a finger exploring it
// (a screen reader is on) is handed to the screen reader, not taken for a touch.
func TestAHoveringPenMovesTheCursorAndAnExploringFingerIsTheReaders(test *testing.T) {
	state, router := input.NewState(), touchRouter{}
	router.follow(state, motionEvent{action: actionHoverMove, pointers: []touchPoint{penTip}}, screenScale)
	if state.CursorX != float64(penTip.x/screenScale) || state.CursorY != float64(penTip.y/screenScale) {
		test.Errorf("a hovering pen left the cursor at %v,%v", state.CursorX, state.CursorY)
	}
	if _, explored := router.follow(state, motionEvent{action: actionHoverMove, pointers: []touchPoint{restingHand}},
		screenScale); !explored || len(state.Touches()) != 0 {
		test.Errorf("an exploring finger was not the screen reader's (explored %v), or left a touch", explored)
	}
}

// A pen's side button held as it touches presses the right button, as Android's views open a
// context menu for it.
func TestAPenTouchingWithItsSideButtonPressesTheRightButton(test *testing.T) {
	state, router := input.NewState(), touchRouter{}
	router.follow(state, motionEvent{action: actionDown, pointers: []touchPoint{penTip}, buttons: buttonStylusPrimary},
		screenScale)
	if !state.Button(input.MouseRight) || state.Button(input.MouseLeft) {
		test.Error("a pen touching with its side button did not press the right button alone")
	}
}
