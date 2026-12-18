package nintendo3ds

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/input"
)

func TestTheCrossIsTheArrowKeys(test *testing.T) {
	state := input.NewState()
	var controls Controls
	controls.Apply(state, Reading{Held: ButtonUp | ButtonL})
	if !state.Down(input.KeyUp) || !state.Pressed(input.KeyUp) || !state.Down(input.KeyMinus) {
		test.Fatal("up and L should hold the up arrow and minus")
	}
	state.Feed().EndFrame()
	controls.Apply(state, Reading{})
	if state.Down(input.KeyUp) || state.Down(input.KeyMinus) {
		test.Fatal("letting go should release the keys")
	}
}

func TestBIsTheSystemsBack(test *testing.T) {
	state := input.NewState()
	var controls Controls
	controls.Apply(state, Reading{Held: ButtonB})
	if !state.Down(input.KeyEscape) {
		test.Fatal("B should hold Escape")
	}
	state.Feed().EndFrame()
	if !state.Feed().BackUnanswered() {
		test.Fatal("B should be the system's back")
	}
}

func TestDraggingOnTheTouchScreenDragsThePointer(test *testing.T) {
	state := input.NewState()
	var controls Controls
	controls.Apply(state, Reading{Held: ButtonTouch, TouchX: 100, TouchY: 50})
	if !state.Button(input.MouseLeft) || state.CursorX != 100 || state.CursorY != 50 {
		test.Fatalf("a touch should press the pointer at 100, 50; it is at %v, %v", state.CursorX, state.CursorY)
	}
	state.Feed().EndFrame()
	controls.Apply(state, Reading{Held: ButtonTouch, TouchX: 130, TouchY: 40})
	if state.CursorDeltaX != 30 || state.CursorDeltaY != -10 {
		test.Fatalf("moved by %v, %v; want 30, -10", state.CursorDeltaX, state.CursorDeltaY)
	}
	state.Feed().EndFrame()
	controls.Apply(state, Reading{}) // lifted: libctru reports no position
	if state.Button(input.MouseLeft) || !state.ButtonReleased(input.MouseLeft) {
		test.Fatal("lifting the finger should release the pointer")
	}
}

// A touch is read in the touch screen's pixels, so the input's window is that screen: a program
// that turns a touch into a ray (viewpoint.RayThrough) needs the size the touch is measured in.
func TestTheInputsWindowIsTheTouchScreen(test *testing.T) {
	state := input.NewState()
	var controls Controls
	controls.Apply(state, Reading{})
	if state.WindowWidth != SecondScreenWidth || state.WindowHeight != SecondScreenHeight {
		test.Errorf("the input's window is %d × %d, want the touch screen's %d × %d",
			state.WindowWidth, state.WindowHeight, SecondScreenWidth, SecondScreenHeight)
	}
}

func TestTheCirclePadRestsInItsDeadZone(test *testing.T) {
	if x, y := (Reading{StickX: 10, StickY: -8}).Stick(); x != 0 || y != 0 {
		test.Fatalf("a slight touch gives %v, %v; want 0, 0", x, y)
	}
	if x, y := (Reading{StickX: 156, StickY: -200}).Stick(); x != 1 || y != -1 {
		test.Fatalf("the edge gives %v, %v; want 1, -1", x, y)
	}
}

func TestTheCirclePadIsTheMainStick(test *testing.T) {
	state := input.NewState()
	var controls Controls
	controls.Apply(state, Reading{StickX: 156, StickY: 0})
	if x, y := state.Stick(); x != 1 || y != 0 {
		test.Fatalf("the pad at its right edge is the stick right: %v, %v", x, y)
	}
	controls.Apply(state, Reading{StickX: 5, StickY: -5})
	if x, y := state.Stick(); x != 0 || y != 0 {
		test.Fatalf("the pad at rest is no stick: %v, %v", x, y)
	}
}

func TestTheCStickRestsInItsDeadZoneAndReachesOne(test *testing.T) {
	if x, y := (Reading{RightStickX: 10, RightStickY: -8}).RightStick(); x != 0 || y != 0 {
		test.Fatalf("a C-stick a little off centre reads %v, %v", x, y)
	}
	if x, y := (Reading{RightStickX: 146, RightStickY: -200}).RightStick(); x != 1 || y != -1 {
		test.Fatalf("a C-stick at its edge reads %v, %v", x, y)
	}
}

func TestTheGyroscopesStepsAreDividedIntoDegreesASecond(test *testing.T) {
	if turn := gyroscopeFrom(140, -70, 14, 14); turn != (Gyroscope{Roll: 10, Pitch: -5, Yaw: 1}) {
		test.Fatalf("140, -70 and 14 steps at 14 a degree read %+v", turn)
	}
}

func TestTheCStickIsTheSecondStick(test *testing.T) {
	var controls Controls
	state := input.NewState()
	controls.Apply(state, Reading{RightStickX: 146, RightStickY: 146})
	if x, y := state.RightStick(); x != 1 || y != 1 {
		test.Fatalf("the C-stick up and right reads as the right stick at %v, %v", x, y)
	}
}

// A button held from reading to reading is pressed once and let go once, and B held is one back:
// the hardware is read every frame, and a held button must not press again each time.
func TestAButtonHeldOverManyReadingsIsPressedAndLetGoOnce(test *testing.T) {
	state := input.NewState()
	var controls Controls
	controls.Apply(state, Reading{Held: ButtonA | ButtonB})
	state.Feed().EndFrame()
	if !state.Feed().BackUnanswered() {
		test.Fatal("B pressed is the system's back")
	}
	for range 3 {
		controls.Apply(state, Reading{Held: ButtonA | ButtonB})
		if state.Pressed(input.KeyEnter) || !state.Down(input.KeyEnter) {
			test.Fatalf("A held: pressed %v, down %v; want held, not pressed again", state.Pressed(input.KeyEnter), state.Down(input.KeyEnter))
		}
		state.Feed().EndFrame()
	}
	if state.Feed().BackUnanswered() {
		test.Error("B held is a back again at every reading")
	}
	controls.Apply(state, Reading{})
	if state.Down(input.KeyEnter) || state.Down(input.KeyEscape) {
		test.Error("A and B let go are still down")
	}
}

// The circle pad pushed into a corner, past its reach on both axes, stays within -1 to 1 on each,
// and a push just past the dead zone is no longer at rest.
func TestTheCirclePadInACornerStaysWithinOneEachWay(test *testing.T) {
	if x, y := (Reading{StickX: -300, StickY: 300}).Stick(); x != -1 || y != 1 {
		test.Errorf("the pad in a corner gives %v, %v; want -1, 1", x, y)
	}
	justOut := int(math.Ceil(circlePadReach * circlePadDeadZone))
	if x, _ := (Reading{StickX: justOut}).Stick(); x == 0 {
		test.Errorf("the pad at %d, past the dead zone, is at rest", justOut)
	}
}
