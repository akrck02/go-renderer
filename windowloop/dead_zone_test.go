package windowloop

import (
	"testing"

	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/akrck02/go-renderer/input"
)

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
