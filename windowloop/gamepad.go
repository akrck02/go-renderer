package windowloop

import (
	"math"

	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/akrck02/go-renderer/input"
)

// A game pad's two sticks, read every frame from the first pad GLFW knows. GLFW maps every pad it
// recognises to one layout (an Xbox pad's), so a game reads any of them the same way. The window
// loop is the only writer of the sticks on a computer.

// gamePadDeadZone is the share of a stick's reach that counts as at rest: a pad let go reads a
// little off centre.
const gamePadDeadZone = 0.15

// gamePad follows the first game pad from frame to frame, to let its sticks go when it is
// unplugged, and to tell a window that draws on demand when the pad asks for a frame: GLFW raises
// no event for a pad, so the window cannot wait for one.
type gamePad struct {
	present bool
	sticks  [4]float64      // both sticks as last set: left x, y, right x, y
	buttons [15]glfw.Action // the buttons as last set
}

// read copies the first game pad's sticks and buttons into the input state, and lets them go once
// when the pad goes; when a pad connects, it also sets its layout. It tells whether the pad moved
// anything (see follow). GLFW's reading of a pad allocates (its binding returns a new state each
// time), so it is read only while a pad is there.
func (pad *gamePad) read(state *input.State) (active bool) {
	if !glfw.Joystick1.IsGamepad() {
		wasPresent := pad.present
		if wasPresent {
			pad.follow(state, [6]float32{}, [15]glfw.Action{}) // every stick at rest, every button let go
		}
		pad.present = false
		return wasPresent
	}
	if !pad.present {
		// read once on connecting: the GUID's vendor says whose names the buttons carry
		state.Feed().SetPadLayout(input.PadLayoutFromGUID(glfw.Joystick1.GetGUID()))
	}
	pad.present = true
	reading := glfw.Joystick1.GetGamepadState()
	if reading == nil { // the pad went between the calls
		return false
	}
	return pad.follow(state, reading.Axes, reading.Buttons)
}

// follow puts a pad's reading into the input state and tells whether it moves anything: a button
// went down or up, or a stick is off its centre (held, it keeps moving what it steers) or just
// came back to it.
func (pad *gamePad) follow(state *input.State, axes [6]float32, buttons [15]glfw.Action) (active bool) {
	leftX, leftY := stickFromAxes(axes[glfw.AxisLeftX], axes[glfw.AxisLeftY])
	rightX, rightY := stickFromAxes(axes[glfw.AxisRightX], axes[glfw.AxisRightY])
	sticks := [4]float64{leftX, leftY, rightX, rightY}
	active = buttons != pad.buttons || sticks != pad.sticks || sticks != [4]float64{}
	state.Feed().SetStick(leftX, leftY)
	state.Feed().SetRightStick(rightX, rightY)
	buttonsFromPad(state, buttons)
	pad.sticks, pad.buttons = sticks, buttons
	return active
}

// stickFromAxes is a stick from GLFW's axes, which count down as positive, as -1 to 1 with up
// positive, and 0 inside the dead zone. An axis that is not a number or is infinite (a worn or
// badly mapped pad) reads as at rest: NaN differs from itself, so it would look moved every frame.
func stickFromAxes(axisX, axisY float32) (x, y float64) {
	x, y = axisAtRestIfBroken(float64(axisX)), -axisAtRestIfBroken(float64(axisY))
	if math.Hypot(x, y) < gamePadDeadZone {
		return 0, 0
	}
	return x, y
}

// axisAtRestIfBroken is an axis's value, or 0 when it is not a number or is infinite.
func axisAtRestIfBroken(value float64) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}
	return value
}

// buttonsFromPad sets a pad's buttons from GLFW's, which are in the same order as input's.
func buttonsFromPad(state *input.State, buttons [15]glfw.Action) {
	for index, action := range buttons {
		state.Feed().SetPadButton(input.PadButton(index), action == glfw.Press)
	}
}
