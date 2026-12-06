package windowloop

import (
	"math"
	"testing"

	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/akrck02/go-renderer/input"
)

// A pad that reports a broken axis (NaN, as a worn or badly mapped pad can) must not keep the
// loop drawing forever: NaN differs from itself, so a stick that reads it looks moved every frame.
func TestABrokenAxisNeitherReachesTheStickNorKeepsAskingForFrames(test *testing.T) {
	test.Skip("hunter: a NaN axis reaches Stick and asks for a frame every frame (severity 1, pre-existing)")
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
