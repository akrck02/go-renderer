package desktop

import (
	"math"
	"testing"

	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/akrck02/go-renderer/input"
)

func TestAGamePadsStickReadsUpAsPositiveAndRestsInItsDeadZone(test *testing.T) {
	if x, y := stickFromAxes(0.5, -1); x != 0.5 || y != 1 {
		test.Fatalf("a stick pushed up and right reads %v, %v", x, y)
	}
	if x, y := stickFromAxes(0.05, -0.08); x != 0 || y != 0 {
		test.Fatalf("a stick a little off centre reads %v, %v", x, y)
	}
}

func TestAPadsLeftStickIsTheMainOneAndItsRightTheSecond(test *testing.T) {
	state := input.NewState()
	var axes [6]float32
	axes[glfw.AxisLeftX], axes[glfw.AxisLeftY] = 1, 0
	axes[glfw.AxisRightX], axes[glfw.AxisRightY] = 0, -1
	new(gamePad).follow(state, axes, [15]glfw.Action{})
	stickX, stickY := state.Stick()
	rightX, rightY := state.RightStick()
	if stickX != 1 || stickY != 0 || rightX != 0 || rightY != 1 {
		test.Fatalf("the left stick right and the right one up read %v, %v and %v, %v", stickX, stickY, rightX, rightY)
	}
}

func TestAPadsButtonsKeepGLFWsOrder(test *testing.T) {
	state := input.NewState()
	var buttons [15]glfw.Action
	buttons[glfw.ButtonStart], buttons[glfw.ButtonA] = glfw.Press, glfw.Press
	buttonsFromPad(state, buttons)
	if !state.PadDown(input.PadStart) || !state.PadDown(input.PadA) || state.PadDown(input.PadB) {
		test.Fatal("the pad's buttons are not read in GLFW's order")
	}
}

func TestAPadAsksForAFrameOnlyWhenItMovesSomething(test *testing.T) {
	state, pad := input.NewState(), &gamePad{}
	var axes [6]float32
	var buttons [15]glfw.Action
	if pad.follow(state, axes, buttons) {
		test.Fatal("a pad at rest asked for a frame")
	}
	buttons[glfw.ButtonA] = glfw.Press
	if !pad.follow(state, axes, buttons) {
		test.Fatal("pressing A asked for no frame")
	}
	if pad.follow(state, axes, buttons) {
		test.Fatal("A held, with nothing else moving, asked for another frame")
	}
	buttons[glfw.ButtonA] = glfw.Release
	if !pad.follow(state, axes, buttons) {
		test.Fatal("letting A go asked for no frame")
	}
	axes[glfw.AxisLeftX] = 1
	for range 2 {
		if !pad.follow(state, axes, buttons) {
			test.Fatal("a stick held to one side keeps steering, so it asks for every frame")
		}
	}
	axes[glfw.AxisLeftX] = 0
	if !pad.follow(state, axes, buttons) || pad.follow(state, axes, buttons) {
		test.Fatal("a stick let go asks for the one frame that shows it at rest, then none")
	}
}

// An infinite axis is as broken as one that is not a number: the stick reads it as at rest, and the
// other axis keeps its own reading.
func TestAnInfiniteAxisReadsAsAtRest(test *testing.T) {
	if x, y := stickFromAxes(float32(math.Inf(1)), -0.5); x != 0 || y != 0.5 {
		test.Errorf("an infinite x and an axis of -0.5 read as %v, %v; want 0, 0.5", x, y)
	}
}

// A pad resting with its sticks a little off centre, as worn sticks do, holds nothing and asks for
// no frame: a window drawing on demand stays asleep.
func TestASticksDriftInsideTheDeadZoneHoldsNothing(test *testing.T) {
	state, pad := input.NewState(), &gamePad{}
	var axes [6]float32
	axes[glfw.AxisLeftX], axes[glfw.AxisLeftY] = 0.1, -0.1
	axes[glfw.AxisRightX] = -0.14
	for range 2 {
		if pad.follow(state, axes, [15]glfw.Action{}) {
			test.Fatal("a stick drifting inside the dead zone asked for a frame")
		}
	}
	if state.AnyHeld() || state.Feed().HasInput() {
		test.Fatal("a stick drifting inside the dead zone counts as held or as input")
	}
}

// A pad that reports a broken axis (NaN, as a worn or badly mapped pad can) must not keep the
// loop drawing forever: NaN differs from itself, so a stick that reads it looks moved every frame.
func TestABrokenAxisNeitherReachesTheStickNorKeepsAskingForFrames(test *testing.T) {
	state := input.NewState()
	pad := new(gamePad)
	var axes [6]float32
	axes[glfw.AxisLeftX] = float32(math.NaN())
	pad.follow(state, axes, [15]glfw.Action{})
	if x, y := state.Stick(); math.IsNaN(x) || math.IsNaN(y) {
		test.Errorf("the stick reads %v, %v", x, y)
	}
	if pad.follow(state, axes, [15]glfw.Action{}) {
		test.Error("an unchanged broken axis still asks for a frame")
	}
}
