package pointerreading

import (
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// Pointers of a touch screen that takes a pen, as Android reports them: a finger and a pen, each
// with the id it keeps while down, in screen pixels.
var (
	restingHand = Point{Finger: 0, X: 400, Y: 600}
	penTip      = Point{Finger: 1, X: 200, Y: 100, Pen: true}
)

// routerStep is one motion event sent through a touch router, and what a program must see after it.
type routerStep struct {
	name          string
	event         Motion
	wantLeft      bool // the left button held
	wantTouches   int
	wantCameDown  bool
	wantExploring bool
}

// runRouter sends each step's event through one router and checks what follows it.
func runRouter(test *testing.T, steps []routerStep) {
	test.Helper()
	state, router := input.NewState(), Router{}
	for _, step := range steps {
		cameDown, explored := router.Follow(state, step.event, screenScale)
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
	second := Point{Finger: 2, X: 500, Y: 700}
	runRouter(test, []routerStep{
		{name: "a finger comes down", event: Motion{Action: ActionDown, Pointers: []Point{restingHand}},
			wantLeft: true, wantTouches: 1, wantCameDown: true},
		{name: "a second finger comes down", event: Motion{Action: ActionPointerDown, ActionPointer: 1,
			Pointers: []Point{restingHand, second}}, wantLeft: false, wantTouches: 2, wantCameDown: true},
	})
}

// A pen that touches first holds the left button; a hand resting beside it is left out. When the
// pen lifts first, Android tells it with POINTER_UP, not UP: the button must go then, or it stays
// held, a drag with nothing touching, until the pen comes back. When the pen touches again with the
// palm still down, Android tells it with POINTER_DOWN: the press begins at once, or a quick tap
// that does not move clicks nothing.
func TestAPenBesideARestingHandPressesAndLetsGoAsItTouchesAndLifts(test *testing.T) {
	runRouter(test, []routerStep{
		{name: "the pen touches", event: Motion{Action: ActionDown, Pointers: []Point{penTip}},
			wantLeft: true, wantCameDown: true},
		{name: "a palm comes down beside it", event: Motion{Action: ActionPointerDown, ActionPointer: 1,
			Pointers: []Point{penTip, restingHand}}, wantLeft: true},
		{name: "the pen lifts, the palm stays", event: Motion{Action: ActionPointerUp, ActionPointer: 0,
			Pointers: []Point{penTip, restingHand}}, wantLeft: false},
		{name: "the palm moves alone", event: Motion{Action: ActionMove, Pointers: []Point{restingHand}},
			wantLeft: false},
		{name: "the pen touches again", event: Motion{Action: ActionPointerDown, ActionPointer: 1,
			Pointers: []Point{restingHand, penTip}}, wantLeft: true, wantCameDown: true},
		{name: "the pen lifts again", event: Motion{Action: ActionPointerUp, ActionPointer: 1,
			Pointers: []Point{restingHand, penTip}}, wantLeft: false},
		{name: "the palm lifts", event: Motion{Action: ActionUp, Pointers: []Point{restingHand}},
			wantLeft: false},
	})
}

// A touch keeps the route it began with until every pointer lifts: a pen that comes down beside a
// finger already touching is one more finger, so switching halfway leaves no button held or touch
// down for good.
func TestAPenThatJoinsAFingersTouchIsOneMoreFinger(test *testing.T) {
	runRouter(test, []routerStep{
		{name: "a finger comes down", event: Motion{Action: ActionDown, Pointers: []Point{restingHand}},
			wantLeft: true, wantTouches: 1, wantCameDown: true},
		{name: "the pen comes down beside it", event: Motion{Action: ActionPointerDown, ActionPointer: 1,
			Pointers: []Point{restingHand, penTip}}, wantTouches: 2, wantCameDown: true},
		{name: "the finger lifts, the pen stays", event: Motion{Action: ActionPointerUp, ActionPointer: 0,
			Pointers: []Point{restingHand, penTip}}, wantTouches: 1},
		{name: "the pen lifts", event: Motion{Action: ActionUp, Pointers: []Point{penTip}}},
	})
}

// A hover belongs to no touch: a pen above the screen moves the cursor, and a finger exploring it
// (a screen reader is on) is handed to the screen reader, not taken for a touch.
func TestAHoveringPenMovesTheCursorAndAnExploringFingerIsTheReaders(test *testing.T) {
	state, router := input.NewState(), Router{}
	router.Follow(state, Motion{Action: ActionHoverMove, Pointers: []Point{penTip}}, screenScale)
	if state.CursorX != float64(penTip.X/screenScale) || state.CursorY != float64(penTip.Y/screenScale) {
		test.Errorf("a hovering pen left the cursor at %v,%v", state.CursorX, state.CursorY)
	}
	if _, explored := router.Follow(state, Motion{Action: ActionHoverMove, Pointers: []Point{restingHand}},
		screenScale); !explored || len(state.Touches()) != 0 {
		test.Errorf("an exploring finger was not the screen reader's (explored %v), or left a touch", explored)
	}
}

// A pen's side button held as it touches presses the right button, as Android's views open a
// context menu for it.
func TestAPenTouchingWithItsSideButtonPressesTheRightButton(test *testing.T) {
	state, router := input.NewState(), Router{}
	router.Follow(state, Motion{Action: ActionDown, Pointers: []Point{penTip}, Buttons: buttonStylusPrimary},
		screenScale)
	if !state.Button(input.MouseRight) || state.Button(input.MouseLeft) {
		test.Error("a pen touching with its side button did not press the right button alone")
	}
}

// A touch screen sends an event for every move of every finger, many a frame: following fingers,
// a pen and a mouse through a whole gesture allocates nothing.
func TestFollowingFingersAPenAndAMouseAllocatesNothing(test *testing.T) {
	state := input.NewState()
	router, mouse := &Router{}, &MouseReader{}
	finger, pen := []Point{{Finger: 1, X: 10, Y: 10}}, []Point{{Finger: 2, X: 20, Y: 20, Pen: true}}
	gesture := func() {
		for _, pointers := range [][]Point{finger, pen} {
			for _, action := range []Action{ActionDown, ActionMove, ActionUp, ActionHoverMove} {
				router.Follow(state, Motion{Action: action, Pointers: pointers}, 2)
			}
		}
		mouse.Follow(state, 30, 40, 2, 1)
		mouse.Follow(state, 35, 40, 2, 0)
		mouse.Scroll(state, 1, 0)
		state.Feed().EndFrame()
	}
	gesture() // the state's own room is made once
	if allocations := testing.AllocsPerRun(100, gesture); allocations != 0 {
		test.Errorf("a gesture allocated %v times", allocations)
	}
}
